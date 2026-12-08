package management

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
)

func TestRequestScopedRetryProviderPatchesPersistAndClear(t *testing.T) {
	for _, tc := range []struct {
		name  string
		patch func(*Handler, *gin.Context)
	}{
		{"gemini", (*Handler).PatchGeminiKey}, {"interactions", (*Handler).PatchInteractionsKey},
		{"claude", (*Handler).PatchClaudeKey}, {"codex", (*Handler).PatchCodexKey},
		{"xai", (*Handler).PatchXAIKey}, {"meta", (*Handler).PatchMetaKey},
		{"vertex", (*Handler).PatchVertexCompatKey}, {"openai", (*Handler).PatchOpenAICompat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{
				GeminiKey: []config.GeminiKey{{APIKey: "test"}}, InteractionsKey: []config.GeminiKey{{APIKey: "test"}},
				ClaudeKey: []config.ClaudeKey{{APIKey: "test"}}, CodexKey: []config.CodexKey{{APIKey: "test", BaseURL: "https://example.test"}},
				XAIKey: []config.XAIKey{{APIKey: "test", BaseURL: "https://example.test"}}, MetaKey: []config.MetaKey{{APIKey: "test"}},
				VertexCompatAPIKey: []config.VertexCompatKey{{APIKey: "test"}}, OpenAICompatibility: []config.OpenAICompatibility{{Name: "test", BaseURL: "https://example.test"}},
			}
			h := &Handler{cfg: cfg, configFilePath: writeTestConfigFile(t)}
			for _, rules := range []string{`[{"status":503,"match":["busy"],"action":"continue","retry-count":2,"retry-interval-seconds":3}]`, `[]`} {
				rec := httptest.NewRecorder()
				ctx, _ := gin.CreateTestContext(rec)
				ctx.Request = httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{"index":0,"value":{"request-scoped-errors":`+rules+`}}`))
				ctx.Request.Header.Set("Content-Type", "application/json")
				tc.patch(h, ctx)
				if rec.Code != 200 {
					t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
				}
				data, errRead := os.ReadFile(h.configFilePath)
				if errRead != nil {
					t.Fatal(errRead)
				}
				saved, errParse := config.ParseConfigBytes(data)
				if errParse != nil {
					t.Fatal(errParse)
				}
				got := map[string][]config.RequestScopedErrorRule{
					"gemini": saved.GeminiKey[0].RequestScopedErrors, "interactions": saved.InteractionsKey[0].RequestScopedErrors,
					"claude": saved.ClaudeKey[0].RequestScopedErrors, "codex": saved.CodexKey[0].RequestScopedErrors,
					"xai": saved.XAIKey[0].RequestScopedErrors, "meta": saved.MetaKey[0].RequestScopedErrors,
					"vertex": saved.VertexCompatAPIKey[0].RequestScopedErrors, "openai": saved.OpenAICompatibility[0].RequestScopedErrors,
				}[tc.name]
				if rules == `[]` {
					if len(got) != 0 {
						t.Fatalf("rules not cleared: %+v", got)
					}
				} else if len(got) != 1 || got[0].RetryCount != 2 || got[0].RetryIntervalSeconds != 3 {
					t.Fatalf("rules lost: %+v", got)
				}
			}
		})
	}
}
