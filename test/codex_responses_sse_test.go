package test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	runtimeexecutor "github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor"
	_ "github.com/router-for-me/CLIProxyAPI/v8/internal/translator"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/api/handlers"
	openaihandlers "github.com/router-for-me/CLIProxyAPI/v8/sdk/api/handlers/openai"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestCodexResponsesSSEPreservesTerminalAfterDataOnlyMetadata(t *testing.T) {
	const upstream = "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_test\"}}\n\n" +
		"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"output_index\":0,\"content_index\":0,\"delta\":\"OK\"}\n\n" +
		"data: {\"type\":\"response.metadata\"}\n\n" +
		"event: response.output_text.done\ndata: {\"type\":\"response.output_text.done\",\"output_index\":0,\"content_index\":0,\"text\":\"OK\"}\n\n" +
		"event: response.output_item.done\ndata: {\"type\":\"response.output_item.done\",\"output_index\":0,\"item\":{\"id\":\"msg_test\",\"type\":\"message\",\"phase\":\"final_answer\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"OK\"}]}}\n\n" +
		"event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_test\",\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":4,\"output_tokens\":1,\"total_tokens\":5}}}\n\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, upstream)
	}))
	t.Cleanup(server.Close)
	gin.SetMode(gin.TestMode)

	for _, buffered := range []bool{false, true} {
		t.Run(fmt.Sprintf("buffered=%t", buffered), func(t *testing.T) {
			const model = "codex-test-sse-frames"
			const authID = "codex-test-sse-framing-key"
			registry.GetGlobalRegistry().RegisterClient(authID, "codex", []*registry.ModelInfo{{ID: model}})
			t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(authID) })

			cfg := &config.Config{}
			cfg.Codex.StreamBootstrapBuffering = buffered
			manager := cliproxyauth.NewManager(nil, nil, nil)
			manager.RegisterExecutor(runtimeexecutor.NewCodexExecutor(cfg))
			if _, errRegister := manager.Register(t.Context(), &cliproxyauth.Auth{
				ID: authID, Provider: "codex", Status: cliproxyauth.StatusActive,
				Attributes: map[string]string{"base_url": server.URL, "api_key": "test"},
			}); errRegister != nil {
				t.Fatal(errRegister)
			}

			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/responses",
				strings.NewReader(fmt.Sprintf(`{"model":%q,"input":"hello","stream":true}`, model)))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Request.Header.Set("User-Agent", "pi-test/1.0")
			h := openaihandlers.NewOpenAIResponsesAPIHandler(handlers.NewBaseAPIHandlers(&cfg.SDKConfig, manager))
			h.Responses(c)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
			}

			wantTypes := []string{"response.created", "response.output_text.delta", "response.output_text.done", "response.output_item.done", "response.completed"}
			var frameIndex int
			for _, frame := range strings.Split(recorder.Body.String(), "\n\n") {
				if strings.TrimSpace(frame) == "" {
					continue
				}
				var event string
				var dataLines []string
				for _, line := range strings.Split(frame, "\n") {
					if value, ok := strings.CutPrefix(line, "event:"); ok {
						event = strings.TrimSpace(value)
					} else if value, ok := strings.CutPrefix(line, "data:"); ok {
						dataLines = append(dataLines, strings.TrimPrefix(value, " "))
					}
				}
				data := strings.Join(dataLines, "\n")
				typ := ojson.Get(data, "type").String()
				if !ojson.Valid(data) || frameIndex >= len(wantTypes) || typ != wantTypes[frameIndex] || event != typ {
					t.Fatalf("frame %d: event=%q data.type=%q, want matching event and payload types in %v; body=%q", frameIndex, event, typ, wantTypes, recorder.Body.String())
				}
				if typ == "response.completed" && (ojson.Get(data, "response.id").String() != "resp_test" ||
					ojson.Get(data, "response.usage.total_tokens").Int() != 5 || ojson.Get(data, "response.output.0.id").String() != "msg_test") {
					t.Fatalf("terminal frame lost the response ID, usage, or output: %s", data)
				}
				frameIndex++
			}
			if frameIndex != len(wantTypes) {
				t.Fatalf("got %d frames, want %d: %s", frameIndex, len(wantTypes), recorder.Body.String())
			}
		})
	}
}
