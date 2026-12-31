package executor

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestCodexWebsocketUsageKeepsHandshakeIdentity(t *testing.T) {
	reporter := helps.NewUsageReporter(t.Context(), "codex", "test", nil)
	headers := http.Header{"User-Agent": {"client/1"}, "Originator": {"client"}, "Version": {"1"}}
	original := helps.CaptureUpstreamIdentity(headers)
	closer := &websocketConnectionCloser{identity: original}
	headers.Set("Originator", "new-client")
	headers.Set("Version", "2")
	recordWebsocketIdentity(reporter, closer, nil, headers)
	if reporter.UpstreamIdentity() != original {
		t.Fatal("reused connection reported new request headers")
	}
	recordWebsocketIdentity(reporter, nil, &http.Response{StatusCode: 429}, headers)
	if reporter.UpstreamIdentity() != helps.CaptureUpstreamIdentity(headers) {
		t.Fatal("rejected handshake did not report its own headers")
	}
}

func TestCodexAPIKeyHeaderProfileAcrossTransports(t *testing.T) {
	const desktop = "Codex Desktop/0.180.0-alpha.5 (Windows 10.0.26100; x86_64) unknown (Codex Desktop; 26.1218.42203)"
	for _, path := range []string{"upstream", "oauth", "legacy"} {
		t.Run(path, func(t *testing.T) {
			profile := `{user-agent: "` + desktop + `", originator: "Codex Desktop", beta-features: multi_agent}`
			raw := "codex-header-defaults: " + profile
			switch path {
			case "upstream":
				raw = "config-version: 8\nupstream: {codex: {header-defaults: " + profile + "}}"
			case "oauth":
				raw = "config-version: 8\noauth: {providers: {codex: {header-defaults: " + profile + "}}}"
			}
			cfg, err := config.ParseConfigBytes([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			cfg = cfg.ForAPIKey()
			auth := &coreauth.Auth{Provider: "codex", Attributes: map[string]string{coreauth.AttributeAuthKind: coreauth.AuthKindAPIKey}}
			client := http.Header{"User-Agent": {"client/1"}, "Originator": {"client"}, "Version": {"1"}}
			for _, mode := range []string{"http", "sse", "ws"} {
				r := httptest.NewRequest(http.MethodPost, "https://example.com", nil)
				if mode == "ws" {
					r.Header, err = applyCodexWebsocketHeaders(t.Context(), r.Header, auth, "token", cfg, true, client)
				} else {
					err = applyCodexHeadersFromSources(r, auth, "token", mode == "sse", cfg, client)
				}
				if err != nil {
					t.Fatal(err)
				}
				applyModelHeaderOverrides(r.Header, "gpt-5.6-luna", cfg, auth, client)
				for key, want := range map[string]string{"User-Agent": desktop, "Originator": "Codex Desktop", "Version": "0.180.0-alpha.5", "X-Codex-Beta-Features": "multi_agent"} {
					if got := r.Header.Get(key); got != want {
						t.Errorf("%s: %s = %q, want %q", mode, key, got, want)
					}
				}
			}
		})
	}
}

func TestCodexHeaderProfileAcrossTransports(t *testing.T) {
	cfg, errParse := config.ParseConfigBytes([]byte(`config-version: 8
upstream:
  codex:
    cloak-non-codex-only: true
oauth:
  providers:
    codex:
      header-defaults:
        user-agent: codex-tui/1.2.3
        originator: configured
        beta-features: configured-beta
client:
  codex:
    extra-user-agents: [my-editor]
`))
	if errParse != nil {
		t.Fatal(errParse)
	}
	if !cfg.ForAPIKey().Codex.CloakNonCodexOnly {
		t.Fatal("filter must be global")
	}
	for _, tc := range []struct {
		ua            string
		force, bypass bool
	}{
		{"other/1", false, false}, {"codex_cli_rs/2.0", false, true}, {"my-editor/3", false, true}, {"codex-tui/1", true, false},
	} {
		a := &coreauth.Auth{Provider: "codex", Metadata: map[string]any{"account_id": "local"}}
		if tc.force {
			a.Metadata["codex_cloaking"] = true
		}
		client := http.Header{"User-Agent": {tc.ua}, "Version": {"original"}, "Originator": {"client"}, "X-Codex-Beta-Features": {"client-beta"}, "X-Client-Request-Id": {"unchanged"}}
		client.Set("OpenAI-Beta", "responses_websockets=2024-01-01")
		for _, mode := range []string{"http", "sse", "ws", "image"} {
			t.Run(tc.ua+"/"+mode, func(t *testing.T) {
				r := httptest.NewRequest(http.MethodPost, "https://example.com", nil)
				switch mode {
				case "ws":
					var err error
					r.Header, err = applyCodexWebsocketHeaders(t.Context(), r.Header, a, "token", cfg, true, client)
					if err != nil {
						t.Fatal(err)
					}
				case "image":
					applyCodexDirectImageHeaders(r, a, "token", false, cfg, client)
				default:
					applyCodexHeadersFromSources(r, a, "token", mode == "sse", cfg, client)
				}
				applyModelHeaderOverrides(r.Header, "gpt-5.6-luna", cfg, a, client)
				want := map[string]string{"User-Agent": "codex-tui/1.2.3", "Version": "1.2.3", "Originator": "configured", "X-Codex-Beta-Features": "configured-beta"}
				if mode == "ws" {
					want["OpenAI-Beta"] = codexResponsesWebsocketBetaHeaderValue
				}
				for key, value := range want {
					if tc.bypass {
						value = client.Get(key)
					}
					if got := r.Header.Get(key); got != value {
						t.Errorf("%s=%q, want %q", key, got, value)
					}
				}
				if r.Header.Get("X-Client-Request-Id") != "unchanged" || r.Header.Get("Authorization") != "Bearer token" || headerValueCaseInsensitive(r.Header, "ChatGPT-Account-ID") != "local" {
					t.Error("wrong dynamic headers")
				}
			})
		}
	}
}
