package executor

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/api/handlers"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/api/handlers/claude"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestClaudeScopedRetryMessagesEndpoint(t *testing.T) {
	const start = ": heartbeat\n\nevent: message_start\ndata: " + `{"type":"message_start","message":{"id":"failed-id","content":[]}}` + "\n\n" +
		"event: ping\ndata: {\"type\":\"ping\"}\n\n" +
		`data: {"type":"content_block_start","content_block":{"type":"text","text":""}}` + "\n\n"
	const failure = "event: error\ndata: " + `{"type":"error","error":{"type":"api_error","message":"Upstream HTTP 429: Quota exceeded"}}` + "\n\n"
	const delta = `data: {"type":"content_block_delta","delta":{"type":"text_delta","text":"hello"}}` + "\n\n"
	const stop = "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"
	success := strings.Replace(start, "failed-id", "success-id", 1) + delta + stop
	for _, tc := range []struct {
		name     string
		first    string
		attempts int32
	}{
		{"handshake", start + failure, 2},
		{"error_first", failure, 2},
		{"empty_delta", start + strings.Replace(delta, "hello", "", 1) + failure, 2},
		{"empty_block", start + `data: {"type":"content_block_stop"}` + "\n\n" + failure, 2},
		{"early_eof", start, 2},
		{"exhausted", start + failure, 11},
		{"mixed_http_sse", start + failure, 11},
		{"filtered", start + failure, 1},
		{"disabled", start + failure, 1},
		{"text", start + delta + failure, 1},
		{"whitespace", start + strings.Replace(delta, "hello", " ", 1) + failure, 1},
		{"initial_content", strings.Replace(start, `"content":[]`, `"content":[{"type":"text","text":"hello"}]`, 1) + failure, 1},
		{"unknown", start + `data: {"type":"future_event"}` + "\n\n" + failure, 1},
		{"thinking", start + `data: {"type":"content_block_delta","delta":{"type":"thinking_delta","thinking":"idea"}}` + "\n\n" + failure, 1},
		{"tool", start + `data: {"type":"content_block_start","content_block":{"type":"tool_use","id":"tool_1"}}` + "\n\n" + failure, 1},
		{"buffer_limit", start + strings.Repeat(": heartbeat\n\n", 512) + failure, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				if tc.name == "mixed_http_sse" && n == 1 {
					http.Error(w, "gateway failure", http.StatusBadGateway)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if n == 1 || tc.name == "exhausted" || tc.name == "mixed_http_sse" {
					_, _ = io.WriteString(w, tc.first)
					return
				}
				_, _ = io.WriteString(w, success)
			}))
			defer server.Close()
			rule := config.RequestScopedErrorRule{Status: 502, Action: "continue", RetryCount: 10}
			if tc.name == "filtered" {
				rule.Match = []string{"unrelated"}
			}
			if tc.name == "disabled" {
				rule.RetryCount = 0
			}
			cfg := &config.Config{ClaudeKey: []config.ClaudeKey{{APIKey: "test", BaseURL: server.URL, RequestScopedErrors: []config.RequestScopedErrorRule{rule}}}}
			manager := cliproxyauth.NewManager(nil, nil, nil)
			manager.SetConfig(cfg)
			manager.RegisterExecutor(NewClaudeExecutor(cfg))
			a := &cliproxyauth.Auth{ID: t.Name(), Provider: "claude", Status: cliproxyauth.StatusActive, Attributes: map[string]string{
				"api_key": "test", "base_url": server.URL, "source": "config:claude[0]", "config_index": "0",
			}}
			if _, err := manager.Register(cliproxyauth.WithSkipPersist(t.Context()), a); err != nil {
				t.Fatal(err)
			}
			registry.GetGlobalRegistry().RegisterClient(a.ID, a.Provider, []*registry.ModelInfo{{ID: "gemini-4-neon"}})
			defer registry.GetGlobalRegistry().UnregisterClient(a.ID)
			router := gin.New()
			router.POST("/v1/messages", claude.NewClaudeCodeAPIHandler(handlers.NewBaseAPIHandlers(&cfg.SDKConfig, manager)).ClaudeMessages)
			req := httptest.NewRequest(http.MethodPost, "/v1/messages?beta=true", strings.NewReader(`{"model":"gemini-4-neon","messages":[{"role":"user","content":"hi"}],"max_tokens":64,"stream":true}`))
			req.Header.Set("Content-Type", "application/json")
			out := httptest.NewRecorder()
			router.ServeHTTP(out, req)
			body := out.Body.String()
			if calls.Load() != tc.attempts {
				t.Fatalf("attempts=%d want=%d status=%d body=%.500s", calls.Load(), tc.attempts, out.Code, body)
			}
			switch tc.attempts {
			case 2:
				if out.Code != http.StatusOK || body != success {
					t.Fatalf("retry did not deliver only the successful stream: %d %q", out.Code, body)
				}
			case 11:
				if out.Code != http.StatusBadGateway || strings.Contains(body, "failed-id") || !strings.Contains(body, "Quota exceeded") {
					t.Fatalf("unexpected exhausted response: %d %q", out.Code, body)
				}
			case 1:
				if out.Code != http.StatusOK || !strings.HasPrefix(body, tc.first) {
					t.Fatalf("passthrough changed: %d %.500s", out.Code, body)
				}
			}
		})
	}
}
