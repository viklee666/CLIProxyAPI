package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestCodexPelicanAndResponsesUpstreamHeaders(t *testing.T) {
	t.Setenv("MANAGEMENT_PASSWORD", "")
	const completed = `{"type":"response.completed","response":{"id":"resp_test","model":"gpt-5-codex","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}]}}`
	profile := http.Header{
		"User-Agent": {"codex-tui/0.162.1 (Windows 10.0.1)"}, "Originator": {"codex-tui"},
		"Version": {"0.162.1"}, "X-Codex-Beta-Features": {"multi_agent"},
	}
	client := http.Header{"User-Agent": {"codex_cli_rs/1.0"}, "Originator": {"codex_cli_rs"}, "Version": {"1.0"}}
	for _, tc := range []struct {
		name         string
		defaults     http.Header
		nonCodexOnly bool
		force        bool
		passThrough  bool
		wantNative   http.Header
	}{
		{name: "built-in"},
		{name: "shared", defaults: profile, wantNative: profile},
		{name: "preserve-native", defaults: profile, nonCodexOnly: true, wantNative: client},
		{name: "credential-enabled", defaults: profile, nonCodexOnly: true, force: true, wantNative: profile},
		{name: "credential-header-references", defaults: profile, passThrough: true, wantNative: client},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captured := make(chan http.Header, 3)
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				captured <- r.Header.Clone()
				if !websocket.IsWebSocketUpgrade(r) {
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = w.Write([]byte("data: " + completed + "\n\n"))
					return
				}
				var upgrader websocket.Upgrader
				conn, err := upgrader.Upgrade(w, r, nil)
				if err != nil {
					t.Error(err)
					return
				}
				defer func() { _ = conn.Close() }()
				if _, _, errRead := conn.ReadMessage(); errRead != nil {
					t.Error(errRead)
					return
				}
				if errWrite := conn.WriteMessage(websocket.TextMessage, []byte(completed)); errWrite != nil {
					t.Error(errWrite)
				}
			}))
			defer upstream.Close()
			cfg := &config.Config{
				SDKConfig: config.SDKConfig{APIKeys: []string{"test-key"}},
				Codex:     config.CodexConfig{CloakNonCodexOnly: tc.nonCodexOnly, FingerprintMode: config.CodexFingerprintFull},
				CodexHeaderDefaults: config.CodexHeaderDefaults{
					UserAgent: tc.defaults.Get("User-Agent"), Originator: tc.defaults.Get("Originator"),
					BetaFeatures: tc.defaults.Get("X-Codex-Beta-Features"),
				},
			}
			cfg.RemoteManagement.SecretKey = "configured-secret"
			s := newTestServerWithConfig(t, cfg, WithLocalManagementPassword("local-test"))
			manager := s.handlers.AuthManager
			manager.RegisterExecutor(executor.NewCodexAutoExecutor(cfg))
			credential := &auth.Auth{
				ID: "header-profile-test", Provider: "codex", Status: auth.StatusActive,
				Metadata: map[string]any{"force_fast": true, "force_ultrafast": true},
				Attributes: map[string]string{
					auth.AttributeAPIKey: "local-key", auth.AttributeAuthKind: auth.AuthKindAPIKey,
					"base_url": upstream.URL, "websockets": "true",
				},
			}
			if tc.passThrough {
				credential.Attributes["header:User-Agent"] = "$User-Agent"
				credential.Attributes["header:Originator"] = "$Originator"
			}
			if tc.force {
				credential.Metadata["codex_cloaking"] = true
			}
			if _, err := manager.Register(t.Context(), credential); err != nil {
				t.Fatal(err)
			}
			models := registry.GetGlobalRegistry()
			models.RegisterClient(credential.ID, credential.Provider, []*registry.ModelInfo{{ID: "gpt-5-codex"}})
			t.Cleanup(func() { models.UnregisterClient(credential.ID) })
			wantNative := tc.wantNative
			check := func(name string, want http.Header, ws bool) {
				t.Helper()
				select {
				case headers := <-captured:
					if strings.EqualFold(headers.Get("Upgrade"), "websocket") != ws {
						t.Fatalf("%s: unexpected upstream transport", name)
					}
					if want == nil {
						// Compare against the actual built-in profile without pinning its version.
						wantNative = make(http.Header)
						for key := range client {
							value := headers.Get(key)
							if value == "" || value == client.Get(key) {
								t.Fatalf("unexpected built-in %s = %q", key, value)
							}
							wantNative.Set(key, value)
						}
						want = wantNative
					}
					for key := range want {
						if got := headers.Values(key); len(got) != 1 || got[0] != want.Get(key) {
							t.Errorf("%s: upstream %s = %q, want %q", name, key, got, want.Get(key))
						}
					}
				default:
					t.Fatalf("%s: no upstream request", name)
				}
			}
			post := func(path, body, key, value string, input http.Header) {
				t.Helper()
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
				req.RemoteAddr = "127.0.0.1:9000"
				req.Header = input.Clone()
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set(key, value)
				rr := httptest.NewRecorder()
				s.engine.ServeHTTP(rr, req)
				if rr.Code != http.StatusOK {
					t.Fatalf("%s: %d %s", path, rr.Code, rr.Body.String())
				}
			}
			post("/v8/management/requests/pelican", `{"auth_id":"header-profile-test","model":"gpt-5-codex","prompt":"hello"}`, "X-Management-Key", "local-test", client)
			check("pelican", tc.defaults, false)
			const body = `{"model":"gpt-5-codex","input":"hello","stream":true}`
			post("/v1/responses", body, "Authorization", "Bearer test-key", client)
			check("SSE", wantNative, false)
			if tc.defaults != nil && !tc.passThrough {
				post("/v1/responses", body, "Authorization", "Bearer test-key", http.Header{"User-Agent": {"pi/1.8.0"}})
				check("non-Codex SSE", tc.defaults, false)
			}

			var requests sync.WaitGroup
			proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				defer requests.Done()
				s.engine.ServeHTTP(w, r)
			}))
			defer func() {
				proxy.Close()
				requests.Wait()
			}()
			headers := client.Clone()
			headers.Set("Authorization", "Bearer test-key")
			conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(proxy.URL, "http")+"/v1/responses", headers)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			if errWrite := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","model":"gpt-5-codex","input":[]}`)); errWrite != nil {
				t.Fatal(errWrite)
			}
			if _, _, errRead := conn.ReadMessage(); errRead != nil {
				t.Fatal(errRead)
			}
			check("WebSocket", wantNative, true)
		})
	}
}
