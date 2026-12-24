package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/gorilla/websocket"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

func TestCodexFingerprintOutboundRequests(t *testing.T) {
	for _, transport := range []string{"http", "sse", "compact", "websocket", "websocket-stream"} {
		for _, mode := range []string{config.CodexFingerprintOff, config.CodexFingerprintDevice, config.CodexFingerprintSession, config.CodexFingerprintFull} {
			t.Run(transport+"/"+mode, func(t *testing.T) {
				type capturedRequest struct {
					headers http.Header
					body    []byte
				}
				captured := make(chan capturedRequest, 2)
				completed := []byte(`{"type":"response.completed","response":{"id":"resp-fingerprint","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}}`)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if strings.HasPrefix(transport, "websocket") {
						upgrader := websocket.Upgrader{}
						conn, errUpgrade := upgrader.Upgrade(w, r, nil)
						if errUpgrade != nil {
							t.Error(errUpgrade)
							return
						}
						defer func() {
							if errClose := conn.Close(); errClose != nil {
								t.Error(errClose)
							}
						}()
						_, body, errRead := conn.ReadMessage()
						if errRead != nil {
							t.Error(errRead)
							return
						}
						captured <- capturedRequest{r.Header.Clone(), body}
						if errWrite := conn.WriteMessage(websocket.TextMessage, completed); errWrite != nil {
							t.Error(errWrite)
						}
						return
					}
					body, errRead := io.ReadAll(r.Body)
					if errRead != nil {
						t.Error(errRead)
						return
					}
					if r.ContentLength != int64(len(body)) {
						t.Errorf("Content-Length=%d, body=%d", r.ContentLength, len(body))
					}
					captured <- capturedRequest{r.Header.Clone(), body}
					if transport == "compact" {
						w.Header().Set("Content-Type", "application/json")
						_, _ = w.Write([]byte(`{"id":"resp-compact","output":[],"usage":{"input_tokens":1,"output_tokens":1}}`))
					} else {
						w.Header().Set("Content-Type", "text/event-stream")
						_, _ = fmt.Fprintf(w, "data: %s\n\n", completed)
					}
				}))
				defer server.Close()
				cfg := &config.Config{
					SDKConfig: config.SDKConfig{DisableImageGeneration: config.DisableImageGenerationAll},
					Codex:     config.CodexConfig{FingerprintMode: mode, DisableCodexCloaking: true},
				}
				auth := &cliproxyauth.Auth{
					ID: "oauth-fingerprint", Provider: "codex",
					Attributes: map[string]string{"base_url": server.URL},
					Metadata:   map[string]any{"access_token": "local-token", "account_id": "shared-account"},
				}
				var requests []capturedRequest
				for _, client := range []string{"client-a", "client-b"} {
					turnMetadata := `{"sandbox":"workspace","turn_id":"client-turn"}`
					body, errEncode := json.Marshal(map[string]any{
						"model": "gpt-5.4", "prompt_cache_key": client, "input": []any{},
						"client_metadata": map[string]any{
							"session_id": client, "thread_id": client + "-thread", "x-codex-installation-id": client + "-installation",
							"x-codex-turn-metadata": turnMetadata,
						},
					})
					if errEncode != nil {
						t.Fatal(errEncode)
					}
					req := cliproxyexecutor.Request{Model: "gpt-5.4", Payload: body}
					opts := cliproxyexecutor.Options{
						SourceFormat: sdktranslator.FormatCodex,
						Headers: http.Header{"Session-Id": {client}, "Thread-Id": {client + "-thread"},
							"User-Agent": {"client-custom/1.0"}, "Originator": {"client-custom"}, "X-Codex-Turn-Metadata": {turnMetadata}},
					}
					if transport == "compact" {
						opts.Alt = "responses/compact"
					}
					executor := cliproxyauth.ProviderExecutor(NewCodexExecutor(cfg))
					if strings.HasPrefix(transport, "websocket") {
						executor = NewCodexWebsocketsExecutor(cfg)
					}
					if transport == "sse" || transport == "websocket-stream" {
						result, errStream := executor.ExecuteStream(context.Background(), auth, req, opts)
						if errStream != nil {
							t.Fatal(errStream)
						}
						for chunk := range result.Chunks {
							if chunk.Err != nil {
								t.Fatal(chunk.Err)
							}
						}
					} else if _, errExecute := executor.Execute(context.Background(), auth, req, opts); errExecute != nil {
						t.Fatal(errExecute)
					}
					got := <-captured
					requests = append(requests, got)
					if opts.Headers.Get("Session-Id") != client || ojson.GetBytes(req.Payload, "client_metadata.session_id").String() != client {
						t.Fatal("convergence changed the downstream session used for scheduling/replay")
					}
					if got.headers.Get("User-Agent") != "client-custom/1.0" || got.headers.Get("Originator") != "client-custom" || got.headers.Get("Authorization") != "Bearer local-token" {
						t.Fatalf("UA/originator/auth changed: %v", got.headers)
					}
					if mode == config.CodexFingerprintOff {
						if ojson.GetBytes(got.body, "client_metadata.session_id").String() != client || got.headers.Get("X-Codex-Installation-Id") != "" {
							t.Fatal("off mode changed fingerprint")
						}
						continue
					}
					if got.headers.Get("X-Codex-Installation-Id") != ojson.GetBytes(got.body, "client_metadata.x-codex-installation-id").String() {
						t.Fatalf("installation ID mismatch: %s %v", got.body, got.headers)
					}
					if mode == config.CodexFingerprintDevice {
						if ojson.GetBytes(got.body, "client_metadata.session_id").String() != client {
							t.Fatal("device mode changed session")
						}
						continue
					}
					session := ojson.GetBytes(got.body, "client_metadata.session_id").String()
					if got.headers.Get("Session-Id") != session || got.headers.Get("Session_id") != session || ojson.GetBytes(got.body, "prompt_cache_key").String() != session {
						t.Fatalf("session/cache IDs mismatch: %s %v", got.body, got.headers)
					}
					bodyTurn := ojson.GetBytes(got.body, "client_metadata.x-codex-turn-metadata").String()
					if ojson.Get(bodyTurn, "turn_id").String() != ojson.Get(got.headers.Get("X-Codex-Turn-Metadata"), "turn_id").String() {
						t.Fatal("HTTP/WS body and header use different turn IDs")
					}
				}
				if mode != config.CodexFingerprintOff && requests[0].headers.Get("X-Codex-Installation-Id") != requests[1].headers.Get("X-Codex-Installation-Id") {
					t.Fatal("two users of one account did not share installation identity")
				}
				if mode == config.CodexFingerprintSession || mode == config.CodexFingerprintFull {
					if requests[0].headers.Get("Session-Id") != requests[1].headers.Get("Session-Id") || (requests[0].headers.Get("Thread-Id") == requests[1].headers.Get("Thread-Id")) != (mode == config.CodexFingerprintFull) {
						t.Fatal("wrong account/session/thread convergence")
					}
				}
			})
		}
	}
}

func TestCodexFingerprintTakesPrecedenceOverIdentityConfuse(t *testing.T) {
	cfg := &config.Config{
		Codex:   config.CodexConfig{FingerprintMode: config.CodexFingerprintSession, IdentityConfuse: true},
		Routing: config.RoutingConfig{Strategy: "fill-first"},
	}
	auth := &cliproxyauth.Auth{ID: "oauth", Provider: "codex", Metadata: map[string]any{"access_token": "token", "account_id": "account"}}
	body := []byte(`{"prompt_cache_key":"client","client_metadata":{"session_id":"client","x-codex-installation-id":"installation"}}`)
	legacyBody, state := applyCodexIdentityConfuseBody(cfg, auth, body, body)
	if state.enabled || !bytes.Equal(legacyBody, body) {
		t.Fatal("legacy identity-confuse must not remap converged requests")
	}
	headers := http.Header{"Session-Id": {"provider-override"}}
	converged, errApply := helps.ApplyCodexFingerprint(cfg, auth, body, legacyBody, headers, http.Header{"Session-Id": {"client"}})
	if errApply != nil || ojson.GetBytes(converged, "client_metadata.session_id").String() != headers.Get("Session-Id") || headers.Get("Session-Id") == "provider-override" {
		t.Fatalf("convergence did not win over header/identity overrides: %s %v %v", converged, headers, errApply)
	}
	_, directState := applyCodexIdentityConfuseBody(cfg, auth, body, body, false)
	if !directState.enabled {
		t.Fatal("direct image requests should keep their separate legacy identity policy")
	}
	cfg.Codex.FingerprintMode = config.CodexFingerprintOff
	_, state = applyCodexIdentityConfuseBody(cfg, auth, body, body)
	if !state.enabled {
		t.Fatal("disabling convergence should restore legacy identity-confuse behavior")
	}
}
