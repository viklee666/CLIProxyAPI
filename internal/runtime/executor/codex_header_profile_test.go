package executor

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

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
