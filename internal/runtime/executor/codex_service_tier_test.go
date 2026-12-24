package executor

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/gorilla/websocket"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/clientaccess"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/watcher/synthesizer"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	sdktranslator "github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

func TestCodexForcedServiceTierTransports(t *testing.T) {
	for _, mode := range []string{"http", "http-stream", "compact", "ws", "ws-stream"} {
		for _, tc := range []struct {
			name               string
			fast, ultra, group bool
			want               string
		}{
			{name: "client", want: "flex"}, {name: "fast", fast: true, want: "priority"}, {name: "ultra", fast: true, ultra: true, want: "ultrafast"}, {name: "group", fast: true, group: true, want: "ultrafast"},
		} {
			for _, kind := range []string{"oauth", "provider"} {
				t.Run(mode+"/"+tc.name+"/"+kind, func(t *testing.T) {
					captured := make(chan []byte, 1)
					completed := []byte(`{"type":"response.completed","response":{"id":"resp-1","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":0,"total_tokens":1}}}`)
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						if mode == "ws" || mode == "ws-stream" {
							conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
							if err != nil {
								t.Error(err)
								return
							}
							defer func() { _ = conn.Close() }()
							_, body, err := conn.ReadMessage()
							if err != nil {
								t.Error(err)
								return
							}
							captured <- body
							if errWrite := conn.WriteMessage(websocket.TextMessage, completed); errWrite != nil {
								t.Error(errWrite)
							}
						} else {
							body, err := io.ReadAll(r.Body)
							if err != nil {
								t.Error(err)
								return
							}
							captured <- body
							if mode == "compact" {
								w.Header().Set("Content-Type", "application/json")
								_, _ = w.Write([]byte(`{"id":"resp-1","output":[]}`))
								return
							}
							w.Header().Set("Content-Type", "text/event-stream")
							_, _ = fmt.Fprintf(w, "data: %s\n\n", completed)
						}
					}))
					defer server.Close()
					cfg := &config.Config{SDKConfig: config.SDKConfig{DisableImageGeneration: config.DisableImageGenerationAll}}
					auth := &cliproxyauth.Auth{ID: "tier-test", Provider: "codex", Metadata: map[string]any{"access_token": "test", "force_fast": tc.fast, "force_ultrafast": tc.ultra}, Attributes: map[string]string{"base_url": server.URL}}
					if kind == "provider" {
						cfg.CodexKey = []config.CodexKey{{APIKey: "test", BaseURL: server.URL, ForceFast: tc.fast, ForceUltrafast: tc.ultra}}
						auths, err := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{Config: cfg, IDGenerator: synthesizer.NewStableIDGenerator()})
						if err != nil {
							t.Fatal(err)
						}
						auth = auths[0]
					}
					ctx := context.Background()
					if tc.group {
						service, err := clientaccess.New(filepath.Join(t.TempDir(), "groups.sqlite"))
						if err != nil {
							t.Fatal(err)
						}
						defer func() { _ = service.Close() }()
						group, err := service.CreateGroup(ctx, clientaccess.GroupCreate{Name: "tier", ForceUltrafast: true})
						if err != nil {
							t.Fatal(err)
						}
						if _, err := service.ReplaceGroupCredentialBindings(ctx, group.ID, clientaccess.GroupCredentialBindingBatch{AuthIndices: []string{auth.EnsureIndex()}}); err != nil {
							t.Fatal(err)
						}
						ctx = cliproxyexecutor.WithCodexServiceTierResolver(ctx, service)
					}
					req := cliproxyexecutor.Request{Model: "gpt-5-codex", Payload: []byte(`{"model":"gpt-5-codex","service_tier":"flex","input":[]}`)}
					opts := cliproxyexecutor.Options{SourceFormat: sdktranslator.FromString("codex")}
					var exec cliproxyauth.ProviderExecutor = NewCodexExecutor(cfg)
					if mode == "ws" || mode == "ws-stream" {
						exec = NewCodexWebsocketsExecutor(cfg)
					}
					if mode == "compact" {
						opts.Alt = "responses/compact"
					}
					if mode == "http-stream" || mode == "ws-stream" {
						stream, err := exec.ExecuteStream(ctx, auth, req, opts)
						if err != nil {
							t.Fatal(err)
						}
						for chunk := range stream.Chunks {
							if chunk.Err != nil {
								t.Fatal(chunk.Err)
							}
						}
					} else {
						if _, err := exec.Execute(ctx, auth, req, opts); err != nil {
							t.Fatal(err)
						}
					}
					select {
					case body := <-captured:
						if got := ojson.GetBytes(body, "service_tier").String(); got != tc.want {
							t.Fatalf("tier=%q, want %q", got, tc.want)
						}
					default:
						t.Fatal("upstream received no request")
					}
				})
			}
		}
	}
}
