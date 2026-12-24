package management

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/watcher/synthesizer"
)

func TestTurnGuardProviderRoundTrip(t *testing.T) {
	const base = "https://custom.example/v1"
	cfg := &config.Config{
		GeminiKey:           []config.GeminiKey{{APIKey: "a"}},
		InteractionsKey:     []config.GeminiKey{{APIKey: "b"}},
		ClaudeKey:           []config.ClaudeKey{{APIKey: "c", BaseURL: base}},
		CodexKey:            []config.CodexKey{{APIKey: "d", BaseURL: base}, {APIKey: "other", BaseURL: base}},
		MetaKey:             []config.MetaKey{{APIKey: "e", BaseURL: base}},
		XAIKey:              []config.XAIKey{{APIKey: "f", BaseURL: base}},
		VertexCompatAPIKey:  []config.VertexCompatKey{{APIKey: "g", BaseURL: base}},
		OpenAICompatibility: []config.OpenAICompatibility{{Name: "custom", BaseURL: base, APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "h"}, {APIKey: "i"}}}},
	}
	h := &Handler{cfg: cfg, configFilePath: writeTestConfigFile(t)}
	patch := func(fn func(*gin.Context), value string, want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{"index":0,"value":`+value+`}`))
		ctx.Request.Header.Set("Content-Type", "application/json")
		fn(ctx)
		if rec.Code != want {
			t.Fatalf("patch status %d: %s", rec.Code, rec.Body.String())
		}
	}
	check := func(want int) {
		t.Helper()
		auths, err := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{Config: h.cfg, IDGenerator: synthesizer.NewStableIDGenerator()})
		if err != nil || len(auths) != 10 {
			t.Fatalf("auths=%d err=%v", len(auths), err)
		}
		n := 0
		for _, a := range auths {
			if guard, ok := a.ReadMetadata("turn_guard"); ok {
				n++
				if a.ReadAttribute("api_key") == "other" || guard.(config.TurnGuardConfig).MaxTurns != 7 {
					t.Fatalf("bad guard for %s", a.ID)
				}
			}
		}
		if n != want {
			t.Fatalf("enabled %d, want %d", n, want)
		}
	}
	reload := func() {
		t.Helper()
		loaded, err := config.LoadConfig(h.configFilePath)
		if err != nil {
			t.Fatal(err)
		}
		h.cfg = loaded
	}
	check(0)
	for _, fn := range []func(*gin.Context){h.PatchGeminiKey, h.PatchInteractionsKey, h.PatchClaudeKey, h.PatchCodexKey, h.PatchXAIKey, h.PatchMetaKey, h.PatchVertexCompatKey, h.PatchOpenAICompat} {
		patch(fn, `{"turn-guard":{"enabled":true,"max-turns":7,"keep-recent-turns":3,"token-budget":1000}}`, 200)
	}
	reload()
	check(9)
	patch(h.PatchOpenAICompat, `{"priority":1}`, 200)
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	h.GetOpenAICompat(ctx)
	if !ojson.GetBytes(rec.Body.Bytes(), "openai-compatibility.0.turn-guard.enabled").Bool() {
		t.Fatalf("missing guard in GET: %s", rec.Body.String())
	}
	patch(h.PatchOpenAICompat, `{"turn-guard":{"enabled":true,"max-turns":3,"keep-recent-turns":3}}`, 400)
	check(9)
	patch(h.PatchOpenAICompat, `{"turn-guard":{"enabled":false,"max-turns":7}}`, 200)
	reload()
	check(7)
	if g := h.cfg.OpenAICompatibility[0].TurnGuard; g == nil || g.MaxTurns != 7 || g.TokenBudget != 0 {
		t.Fatalf("saved guard: %+v", g)
	}
	patch(h.PatchOpenAICompat, `{"turn-guard":null}`, 200)
	reload()
	if h.cfg.OpenAICompatibility[0].TurnGuard != nil {
		t.Fatal("clear did not persist")
	}
}
