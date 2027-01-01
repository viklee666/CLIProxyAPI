package executor

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/gorilla/websocket"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

const relayHistoryError = `{"message":"Invalid request. Please check your input parameters. [trace_id=0123456789abcdef0123456789abcdef code=30000]","type":"invalid_request_error","param":"","code":"invalid_request_unclassified"}`

func TestCodexEncryptedHistoryRecovery(t *testing.T) {
	for _, transport := range []string{"http", "sse", "websocket"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stream=%t", transport, stream), func(t *testing.T) {
				var attempts atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body []byte
					var err error
					var conn *websocket.Conn
					if transport == "websocket" {
						conn, err = (&websocket.Upgrader{}).Upgrade(w, r, nil)
						if err != nil {
							t.Error(err)
							return
						}
						defer func() { _ = conn.Close() }()
						_, body, err = conn.ReadMessage()
					} else {
						body, err = io.ReadAll(r.Body)
						w.Header().Set("Content-Type", "text/event-stream")
					}
					if err != nil {
						t.Error(err)
						return
					}
					send := func(event string) {
						if conn != nil {
							if errWrite := conn.WriteMessage(websocket.TextMessage, []byte(event)); errWrite != nil {
								t.Error(errWrite)
							}
						} else {
							_, _ = fmt.Fprintf(w, "data: %s\n\n", event)
						}
					}
					root := ojson.ParseBytes(body)
					if root.Get("audit.#").Int() != 1 || root.Get("prompt_cache_key").String() != "stable" {
						t.Errorf("unexpected final payload: %s", body)
					}
					if attempts.Add(1) == 1 {
						if root.Get("input.1.encrypted_content").String() != validCodexReasoningEncryptedContentForTest() {
							t.Errorf("first attempt lost history: %s", body)
						}
						if transport == "http" {
							w.WriteHeader(http.StatusBadRequest)
							_, _ = io.WriteString(w, `{"error":`+relayHistoryError+`}`)
							return
						}
						send(`{"type":"response.created","response":{"id":"resp_rejected","output":[]}}`)
						send(`{"type":"response.failed","response":{"error":` + relayHistoryError + `}}`)
						return
					}
					if root.Get("input.#").Int() != 3 || root.Get("input.0.id").Exists() || root.Get("input.1.id").Exists() ||
						root.Get("input.0.content").String() != "hello" || root.Get("input.1.call_id").String() != "call_1" ||
						root.Get("input.2.call_id").String() != "call_1" || root.Get("input.2.output").String() != "result" ||
						root.Get("input.1.name").String() != "read_file" || root.Get("input.1.arguments").String() != "{}" {
						t.Errorf("unexpected recovery payload: %s", body)
					}
					send(`{"type":"response.completed","response":{"id":"resp_ok","object":"response","status":"completed","output":[]}}`)
				}))
				defer server.Close()
				cfg := &config.Config{CodexKey: []config.CodexKey{{APIKey: "test", BaseURL: server.URL, EncryptedHistoryRecovery: true}}}
				cfg.Payload.Override = []config.PayloadRule{{Models: []config.PayloadModelRule{{Name: "*"}}, Params: map[string]any{"audit.-1": "once"}}}
				mode := "http"
				if transport == "websocket" {
					mode = transport
				}
				exec := codexCredentialBootstrapExecutor(t, mode, cfg)
				auth := newCodexSignatureTestAuth(server.URL)
				payload := `{"model":"gpt-5.4","prompt_cache_key":"stable","input":[{"type":"message","id":"msg_1","role":"user","content":"hello"},{"type":"reasoning","id":"rs_1","encrypted_content":"` + validCodexReasoningEncryptedContentForTest() + `","summary":[]},{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read_file","arguments":"{}"},{"type":"function_call_output","call_id":"call_1","output":"result"}]}`
				req := cliproxyexecutor.Request{Model: "gpt-5.4", Payload: []byte(payload)}
				opts := cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatOpenAIResponse, Stream: stream, OriginalRequest: req.Payload}
				ctx, _ := codexCredentialBootstrapContext(t, mode)
				var output string
				if stream {
					result, err := exec.ExecuteStream(ctx, auth, req, opts)
					if err != nil {
						t.Fatal(err)
					}
					for chunk := range result.Chunks {
						if chunk.Err != nil {
							t.Fatal(chunk.Err)
						}
						output += string(chunk.Payload)
					}
				} else {
					result, err := exec.Execute(ctx, auth, req, opts)
					if err != nil {
						t.Fatal(err)
					}
					output = string(result.Payload)
				}
				if attempts.Load() != 2 || strings.Contains(output, "resp_rejected") || !strings.Contains(output, "resp_ok") || string(req.Payload) != payload {
					t.Fatalf("attempts=%d output=%s", attempts.Load(), output)
				}
			})
		}
	}
}

func TestCodexHistoryRecoveryBoundaries(t *testing.T) {
	const user = `{"role":"user","content":"hello"}`
	const failure = `{"type":"response.failed","response":{"error":` + relayHistoryError + `}}`
	history := user + `,{"type":"reasoning","encrypted_content":"` + validCodexReasoningEncryptedContentForTest() + `","summary":[]}`
	for _, tc := range []struct {
		name, input, extra, event string
		enabled                   bool
		want                      int32
	}{
		{"disabled", history, "", "", false, 1},
		{"no ciphertext", user, "", "", true, 1},
		{"previous response", history, `"previous_response_id":"resp_old",`, "", true, 1},
		{"item reference", history + `,{"type":"item_reference","id":"msg_external"}`, "", "", true, 1},
		{"text committed", history, "", `{"type":"response.output_text.delta","delta":"sent"}`, true, 1},
		{"tool started", history, "", `{"type":"response.output_item.added","item":{"type":"function_call","name":"run"}}`, true, 1},
		{"second rejection", history, "", "", true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				w.Header().Set("Content-Type", "text/event-stream")
				if tc.event != "" {
					_, _ = fmt.Fprintf(w, "data: %s\n\n", tc.event)
				}
				_, _ = fmt.Fprintf(w, "data: %s\n\n", failure)
			}))
			defer server.Close()
			exec := NewCodexExecutor(&config.Config{CodexKey: []config.CodexKey{
				{APIKey: "other", BaseURL: server.URL, EncryptedHistoryRecovery: true},
				{APIKey: "test", BaseURL: server.URL, EncryptedHistoryRecovery: tc.enabled},
			}})
			ctx, _ := codexCredentialBootstrapContext(t, "http")
			req := cliproxyexecutor.Request{Model: "gpt-5.4", Payload: []byte(`{"model":"gpt-5.4",` + tc.extra + `"input":[` + tc.input + `]}`)}
			result, err := exec.ExecuteStream(ctx, newCodexSignatureTestAuth(server.URL), req, cliproxyexecutor.Options{SourceFormat: sdktranslator.FormatOpenAIResponse, Stream: true})
			if err == nil {
				for chunk := range result.Chunks {
					if chunk.Err != nil {
						err = chunk.Err
					}
				}
			}
			if err == nil || !strings.Contains(err.Error(), "code=30000") || attempts.Load() != tc.want {
				t.Fatalf("attempts=%d want=%d err=%v", attempts.Load(), tc.want, err)
			}
		})
	}
}

func TestCodexHistoryRejectionGuard(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   bool
	}{
		{400, relayHistoryError, true},
		{400, `{"code":"invalid_encrypted_content"}`, true},
		{400, `{"code":"thinking_signature_invalid"}`, true},
		{400, `{"message":"The requested item was created under a different Azure OpenAI resource."}`, true},
		{400, `{"code":"invalid_encrypted_content","message":"The encrypted content for item cmp_bad could not be verified."}`, false},
		{400, strings.Replace(relayHistoryError, "code=30000", "code=300001", 1), false},
		{400, strings.Replace(relayHistoryError, "Invalid request.", "Unsupported parameter.", 1), false},
		{400, strings.Replace(relayHistoryError, "invalid_request_unclassified", "content_policy_violation", 1), false},
		{500, relayHistoryError, false},
	} {
		if got := helps.CodexHistoryRejected(tc.status, []byte(`{"error":`+tc.body+`}`)); got != tc.want {
			t.Errorf("recovery = %t for %d %s", got, tc.status, tc.body)
		}
	}
}
