package executor

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/clienterror"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/api/handlers"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/api/handlers/openai"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

func TestCodexScopedRetryResponsesEndpoint(t *testing.T) {
	for _, recoverLast := range []bool{true, false} {
		t.Run(fmt.Sprintf("recover=%t", recoverLast), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				if n == 1 || n == 3 && !recoverLast {
					http.Error(w, "<!DOCTYPE html> private-gateway", http.StatusBadGateway)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				if n == 2 {
					_, _ = fmt.Fprintf(w, "event: response.created\ndata: %s\n\nevent: error\ndata: {\"type\":\"error\",\"error\":{\"code\":\"upstream_http2_stream_error\"}}\n\n", strings.ReplaceAll(codexCreatedEvent, "resp_1", "failed-id"))
					return
				}
				_, _ = fmt.Fprintf(w, "data: %s\n\ndata: %s\n\ndata: %s\n\n", codexCreatedEvent, codexOutputDeltaEvent, codexCompletedEventBody)
			}))
			defer server.Close()
			cfg := &config.Config{CodexKey: []config.CodexKey{{APIKey: "test", BaseURL: server.URL, RequestScopedErrors: []config.RequestScopedErrorRule{{Status: 502, Action: "continue", RetryCount: 2}}}}}
			selector := cliproxyauth.NewAdaptiveSelector(config.AdaptiveRoutingConfig{EWMAAlpha: 0.25})
			manager := cliproxyauth.NewManager(nil, selector, nil)
			manager.SetConfig(cfg)
			manager.RegisterExecutor(NewCodexExecutor(cfg))
			a := codexTestAuth(server.URL)
			a.ID, a.Provider, a.Status = t.Name(), "codex", cliproxyauth.StatusActive
			a.Attributes["source"] = "config:codex[10]"
			a.Attributes["config_index"] = "10"
			if _, err := manager.Register(cliproxyauth.WithSkipPersist(t.Context()), a); err != nil {
				t.Fatal(err)
			}
			const model = "gpt-6.3-astra"
			registry.GetGlobalRegistry().RegisterClient(a.ID, a.Provider, []*registry.ModelInfo{{ID: model}})
			defer registry.GetGlobalRegistry().UnregisterClient(a.ID)
			router := gin.New()
			router.POST("/v1/responses", openai.NewOpenAIResponsesAPIHandler(handlers.NewBaseAPIHandlers(&cfg.SDKConfig, manager)).Responses)
			req := httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-6.3-astra","input":"hello","stream":true}`))
			req.Header.Set("Content-Type", "application/json")
			out := httptest.NewRecorder()
			router.ServeHTTP(out, req)
			body := out.Body.String()
			if calls.Load() != 3 || strings.Contains(body, "failed-id") || strings.Contains(body, "private-gateway") || strings.Contains(body, "upstream_http2") {
				t.Fatalf("attempts=%d status=%d body=%q", calls.Load(), out.Code, body)
			}
			var wantSuccess int64
			if recoverLast {
				wantSuccess = 1
			}
			current, _ := manager.GetByID(a.ID)
			if current.Failed != 3-wantSuccess || current.Success != wantSuccess {
				t.Fatalf("credential history failed=%d success=%d", current.Failed, current.Success)
			}
			scores := selector.Scores("codex", model, []*cliproxyauth.Auth{current})
			if len(scores) != 1 || scores[0].OutcomeSamples != 3 || scores[0].SuccessRate != 0.25*float64(wantSuccess) {
				t.Fatalf("expected one adaptive sample per upstream attempt: %+v", scores)
			}
			if recoverLast {
				if out.Code != 200 || !strings.Contains(body, "response.completed") || strings.Contains(body, "response.failed") || strings.Contains(body, "event: error") {
					t.Fatalf("status=%d body=%q", out.Code, body)
				}
			} else if out.Code != 502 || strings.Contains(body, "response.created") || !strings.Contains(body, "error") {
				t.Fatalf("status=%d body=%q", out.Code, body)
			}
		})
	}
}

func TestCodexConfiguredStreamRetry(t *testing.T) {
	const failure = `{"type":"error","error":{"message":"Upstream HTTP/2 stream failed","code":"upstream_http2_stream_error"},"sequence_number":0}`
	for _, transport := range []string{"http", "websocket", "downstream_websocket"} {
		for _, tc := range []struct {
			name        string
			attempts    int32
			wantSuccess bool
		}{
			{"handshake", 2, true},
			{"empty_deltas", 2, true},
			{"early_eof", 2, true},
			{"empty_eof", 2, true},
			{"reasoning", 1, false},
			{"tool_start", 1, false},
			{"unknown", 1, false},
			{"initial_output", 1, false},
			{"global_buffering", 2, true},
			{"explicit_status", 2, true},
			{"http_then_stream", 3, true},
			{"exhausted", 3, false},
			{"filtered", 1, false},
			{"text", 1, false},
			{"text_on_retry", 2, false},
			{"buffered_text", 3, true},
			{"buffered_reasoning", 2, true},
			{"buffered_function", 2, true},
			{"buffered_hosted_tool", 1, false},
			{"buffered_unknown", 1, false},
			{"buffered_exhausted", 3, false},
			{"buffered_filtered", 1, false},
			{"buffered_eof", 2, true},
			{"buffered_http", 1, false},
			{"buffered_limit", 1, false},
			{"buffered_mixed", 4, true},
			{"untranslated_tool", 1, false},
		} {
			if transport != "http" && (tc.name == "buffered_http" || tc.name == "buffered_eof" || tc.name == "buffered_limit" || tc.name == "buffered_mixed") {
				continue
			}
			if transport != "http" && tc.name == "http_then_stream" || transport == "downstream_websocket" && tc.name == "untranslated_tool" {
				continue
			}
			t.Run(transport+"/"+tc.name, func(t *testing.T) {
				var calls atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					attempt := calls.Add(1)
					if (tc.name == "http_then_stream" || tc.name == "buffered_http" || tc.name == "buffered_mixed") && attempt == 1 {
						http.Error(w, "<!DOCTYPE html> gateway error", http.StatusBadGateway)
						return
					}
					frames := []string{codexCreatedEvent, codexInProgressEvent, codexOutputAddedEvent}
					terminal := failure
					switch tc.name {
					case "explicit_status":
						terminal = strings.Replace(failure, `"type":"error"`, `"type":"error","status":502`, 1)
					case "empty_deltas":
						frames = append(frames, `{"type":"ping"}`, `{"type":"response.reasoning_summary_text.delta","delta":""}`, `{"type":"response.output_text.delta","delta":""}`)
					case "empty_eof":
						frames = nil
					case "buffered_limit":
						frames = append(frames, strings.Replace(codexOutputDeltaEvent, `"hi"`, `"`+strings.Repeat("x", 2<<20)+`"`, 1))
					case "buffered_text", "buffered_exhausted", "buffered_filtered", "buffered_eof", "buffered_mixed":
						for range 64 {
							frames = append(frames, codexOutputDeltaEvent)
						}
					case "buffered_hosted_tool":
						frames = append(frames, `{"type":"response.output_item.added","item":{"type":"mcp_call"}}`)
					case "reasoning", "buffered_reasoning":
						frames = append(frames, `{"type":"response.reasoning_text.delta","delta":"idea"}`)
					case "tool_start", "buffered_function":
						frames = append(frames, `{"type":"response.output_item.added","item":{"type":"function_call","arguments":""}}`)
					case "unknown", "buffered_unknown":
						frames = append(frames, `{"type":"response.future_event"}`)
					case "initial_output":
						frames = []string{`{"type":"response.created","response":{"output":[{"type":"message","content":[{"type":"output_text","text":"hi"}]}]}}`}
					case "text", "text_on_retry":
						if attempt == tc.attempts {
							frames = append(frames, codexOutputDeltaEvent)
						}
					case "untranslated_tool":
						frames = append(frames, codexReleasingFrameCases()[1].frame)
					}
					earlyClose := (tc.name == "early_eof" || tc.name == "empty_eof" || tc.name == "buffered_eof") && attempt == 1
					if !earlyClose {
						frames = append(frames, terminal)
					}
					if tc.wantSuccess && attempt == tc.attempts {
						frames = []string{strings.ReplaceAll(codexCreatedEvent, "resp_1", "success-id"), codexOutputDeltaEvent, strings.ReplaceAll(codexCompletedEventBody, "resp_1", "success-id")}
					}
					if transport == "http" {
						w.Header().Set("Content-Type", "text/event-stream")
						for _, frame := range frames {
							_, _ = fmt.Fprintf(w, ": heartbeat\n\ndata: %s\n\n", frame)
						}
						return
					}
					conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
					if err != nil {
						t.Error(err)
						return
					}
					defer func() { _ = conn.Close() }()
					if _, _, err = conn.ReadMessage(); err != nil {
						return
					}
					for _, frame := range frames {
						if err = conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
							return
						}
					}
					if !earlyClose {
						_, _, _ = conn.ReadMessage()
					}
				}))
				defer server.Close()
				rule := config.RequestScopedErrorRule{Status: 502, Action: "continue", RetryCount: 2}
				if strings.HasPrefix(tc.name, "buffered_") {
					rule.RetryCount = 10
					rule.StreamRetryCount = 2
				}
				if tc.name == "buffered_http" || tc.name == "buffered_reasoning" {
					rule.RetryCount = 0
				}
				if tc.name == "filtered" || tc.name == "buffered_filtered" {
					rule.Match = []string{"other_failure"}
				}
				cfg := codexBufferingConfig(tc.name == "global_buffering")
				cfg.CodexKey = []config.CodexKey{{APIKey: "test", BaseURL: server.URL, RequestScopedErrors: []config.RequestScopedErrorRule{rule}}}
				a := codexTestAuth(server.URL)
				a.Provider, a.ID, a.Status = "codex", t.Name(), cliproxyauth.StatusActive
				a.Attributes["source"] = "config:codex[0]"
				a.Attributes["config_index"] = "0"
				ctx, cancel := codexCredentialBootstrapContext(t, transport)
				defer cancel()
				manager := cliproxyauth.NewManager(nil, &cliproxyauth.FillFirstSelector{}, nil)
				manager.SetConfig(cfg)
				manager.SetRetryConfig(0, 0, 0)
				executor := codexCredentialBootstrapExecutor(t, transport, cfg)
				if ws, ok := executor.(*CodexWebsocketsExecutor); ok {
					defer ws.CloseExecutionSession(t.Name())
				}
				manager.RegisterExecutor(executor)
				req, opts := codexWebsocketRequest()
				opts.Stream = true
				opts.Metadata = map[string]any{cliproxyexecutor.ExecutionSessionMetadataKey: t.Name()}
				if tc.name == "untranslated_tool" {
					opts.ResponseFormat = sdktranslator.FromString("openai")
				}
				registry.GetGlobalRegistry().RegisterClient(a.ID, "codex", []*registry.ModelInfo{{ID: req.Model}})
				defer registry.GetGlobalRegistry().UnregisterClient(a.ID)
				if _, err := manager.Register(cliproxyauth.WithSkipPersist(ctx), a); err != nil {
					t.Fatal(err)
				}
				ctx = cliproxyexecutor.WithRequestRetryState(ctx)
				result, err := manager.ExecuteStream(ctx, []string{"codex"}, req, opts)
				var data string
				if result != nil {
					data, err = drainChunks(result)
				}
				if got := calls.Load(); got != tc.attempts {
					t.Fatalf("attempts=%d want=%d err=%v payload=%s", got, tc.attempts, err, data)
				}
				if tc.wantSuccess {
					if err != nil || !strings.Contains(data, "success-id") || strings.Contains(data, "resp_1") || strings.Contains(data, "upstream_http2") || strings.Count(data, `"type":"response.created"`) != 1 {
						t.Fatalf("unexpected stream err=%v payload=%s", err, data)
					}
					return
				}
				if clienterror.HTTPStatusFromError(err) != http.StatusBadGateway {
					t.Fatalf("expected terminal 502, got %v", err)
				}
				if (tc.name == "exhausted" || tc.name == "buffered_exhausted") && data != "" {
					t.Fatalf("failed handshake leaked: %s", data)
				}
				if tc.name == "filtered" && !strings.Contains(data, "resp_1") {
					t.Fatalf("unmatched error changed stream: %s", data)
				}
				if tc.name == "text" || tc.name == "text_on_retry" || tc.name == "buffered_limit" {
					if strings.Count(data, `"type":"response.output_text.delta"`) != 1 || !cliproxyexecutor.RequestScopedRetriesDisabled(ctx) {
						t.Fatalf("expected exactly one committed text delta: %s", data)
					}
				}
				if tc.name != "filtered" && strings.Contains(err.Error(), "upstream_http2") {
					t.Fatalf("raw gateway error leaked: %v", err)
				}
			})
		}
	}
}
