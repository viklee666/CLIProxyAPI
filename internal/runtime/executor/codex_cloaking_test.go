package executor

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/watcher/synthesizer"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func TestCodexCloakingPerCredential(t *testing.T) {
	for _, globalEnabled := range []bool{false, true} {
		for _, policy := range []string{"inherit", "enabled", "disabled"} {
			for _, kind := range []string{"apikey", "oauth"} {
				t.Run(fmt.Sprintf("global=%t/%s/%s", globalEnabled, policy, kind), func(t *testing.T) {
					cfg := &config.Config{
						Codex:               config.CodexConfig{DisableCodexCloaking: !globalEnabled},
						CodexHeaderDefaults: config.CodexHeaderDefaults{UserAgent: "shared-ua", Originator: "shared-origin", Version: "2.0", BetaFeatures: "shared-beta"},
					}
					auth := &cliproxyauth.Auth{Provider: "codex", Metadata: map[string]any{}}
					wantCloaking := globalEnabled
					if policy != "inherit" {
						wantCloaking = policy == "enabled"
						auth.Metadata["codex_cloaking"] = wantCloaking
					}
					if kind == "apikey" {
						entry := config.CodexKey{APIKey: "test-key", BaseURL: "https://example.com"}
						if policy != "inherit" {
							entry.CodexCloaking = &wantCloaking
						}
						cfg.CodexKey = []config.CodexKey{entry}
						auths, errSynthesize := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{
							Config: cfg, IDGenerator: synthesizer.NewStableIDGenerator(),
						})
						if errSynthesize != nil || len(auths) != 1 {
							t.Fatalf("synthesis: auths=%v err=%v", auths, errSynthesize)
						}
						auth = auths[0]
					}
					if auth.Attributes == nil {
						auth.Attributes = map[string]string{}
					}
					auth.Attributes["header:User-Agent"] = "custom-ua"
					auth.Attributes["header:Originator"] = "custom-origin"
					auth.Attributes["header:X-Unrelated"] = "keep"
					clientHeaders := http.Header{"User-Agent": {"client-ua"}, "Originator": {"client-origin"}, "Version": {"1.0"}, "X-Codex-Beta-Features": {"client-beta"}}
					check := func(headers http.Header) {
						t.Helper()
						const wantUA, wantOrigin = "custom-ua", "custom-origin"
						applyModelHeaderOverrides(headers, "gpt-5.6-luna", cfg, auth)
						if headers.Get("User-Agent") != wantUA || headers.Get("Originator") != wantOrigin {
							t.Fatalf("identity headers = %q / %q, want %q / %q", headers.Get("User-Agent"), headers.Get("Originator"), wantUA, wantOrigin)
						}
						wantVersion, wantBeta := "1.0", "client-beta"
						if wantCloaking {
							wantVersion, wantBeta = "2.0", "shared-beta"
						}
						if headers.Get("Version") != wantVersion || headers.Get("X-Codex-Beta-Features") != wantBeta {
							t.Fatalf("version/beta = %q / %q, want %q / %q", headers.Get("Version"), headers.Get("X-Codex-Beta-Features"), wantVersion, wantBeta)
						}
						if headers.Get("X-Unrelated") != "keep" || headers.Get("Authorization") != "Bearer test-token" {
							t.Fatal("cloaking changed unrelated headers")
						}
					}
					for _, stream := range []bool{false, true} {
						req, errRequest := http.NewRequest(http.MethodPost, "https://example.com/responses", nil)
						if errRequest != nil {
							t.Fatal(errRequest)
						}
						if errHeaders := applyCodexHeadersFromSources(req, auth, "test-token", stream, cfg, clientHeaders); errHeaders != nil {
							t.Fatal(errHeaders)
						}
						check(req.Header)
					}
					for _, native := range []bool{false, true} {
						got, errHeaders := applyCodexWebsocketHeaders(context.Background(), nil, auth, "test-token", cfg, native, clientHeaders)
						if errHeaders != nil {
							t.Fatal(errHeaders)
						}
						check(got)
					}
				})
			}
		}
	}
}
