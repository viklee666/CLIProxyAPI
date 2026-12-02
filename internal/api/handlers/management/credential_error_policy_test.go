package management

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

func TestCredentialErrorPolicyProviderPatches(t *testing.T) {
	for _, tc := range []struct {
		name  string
		patch func(*Handler, *gin.Context)
	}{
		{"gemini", (*Handler).PatchGeminiKey}, {"interactions", (*Handler).PatchInteractionsKey}, {"claude", (*Handler).PatchClaudeKey}, {"codex", (*Handler).PatchCodexKey}, {"xai", (*Handler).PatchXAIKey}, {"meta", (*Handler).PatchMetaKey}, {"vertex", (*Handler).PatchVertexCompatKey}, {"openai", (*Handler).PatchOpenAICompat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.Config{GeminiKey: []config.GeminiKey{{APIKey: "test"}}, InteractionsKey: []config.GeminiKey{{APIKey: "test"}}, ClaudeKey: []config.ClaudeKey{{APIKey: "test"}}, CodexKey: []config.CodexKey{{APIKey: "test", BaseURL: "https://example.com"}}, XAIKey: []config.XAIKey{{APIKey: "test", BaseURL: "https://example.com"}}, MetaKey: []config.MetaKey{{APIKey: "test", BaseURL: "https://example.com"}}, VertexCompatAPIKey: []config.VertexCompatKey{{APIKey: "test", BaseURL: "https://example.com"}}, OpenAICompatibility: []config.OpenAICompatibility{{Name: "test", BaseURL: "https://example.com", APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "test"}}}}}
			h := &Handler{cfg: cfg, configFilePath: writeTestConfigFile(t)}
			for _, value := range []string{`{"cooldown-status-codes":[418],"cooldown-seconds":90,"disable-status-codes":[]}`, `{"cooldown-enabled":true,"disable-enabled":false}`, `{"cooldown-enabled":false,"disable-enabled":true}`, `{"cooldown-enabled":false,"disable-enabled":false,"cooldown-status-codes":[418],"disable-status-codes":[403]}`, `{}`, `null`} {
				rec := httptest.NewRecorder()
				ctx, _ := gin.CreateTestContext(rec)
				ctx.Request = httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(`{"index":0,"value":{"error-policy":`+value+`,"force-fast":true,"force-ultrafast":true}}`))
				ctx.Request.Header.Set("Content-Type", "application/json")
				tc.patch(h, ctx)
				if rec.Code != 200 {
					t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
				}
				policies := map[string]*config.CredentialErrorPolicy{"gemini": cfg.GeminiKey[0].ErrorPolicy, "interactions": cfg.InteractionsKey[0].ErrorPolicy, "claude": cfg.ClaudeKey[0].ErrorPolicy, "codex": cfg.CodexKey[0].ErrorPolicy, "xai": cfg.XAIKey[0].ErrorPolicy, "meta": cfg.MetaKey[0].ErrorPolicy, "vertex": cfg.VertexCompatAPIKey[0].ErrorPolicy, "openai": cfg.OpenAICompatibility[0].ErrorPolicy}
				var expected *config.CredentialErrorPolicy
				if err := json.Unmarshal([]byte(value), &expected); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(policies[tc.name], expected) {
					t.Fatalf("policy changed: got %+v, want %+v", policies[tc.name], expected)
				}
				if tc.name == "codex" && (!cfg.CodexKey[0].ForceFast || !cfg.CodexKey[0].ForceUltrafast) {
					t.Fatal("tier flags lost")
				}
				if tc.name == "openai" {
					items := h.openAICompatibilityWithAuthIndex()
					if items[0].ErrorPolicy != policies[tc.name] {
						t.Fatal("GET lost policy")
					}
				}
			}
		})
	}
}

func TestCredentialErrorPolicyOAuthPatchAndReenable(t *testing.T) {
	manager := coreauth.NewManager(&memoryAuthStore{}, nil, nil)
	auth := &coreauth.Auth{ID: "policy.json", FileName: "policy.json", Provider: "codex", Status: coreauth.StatusActive, Metadata: map[string]any{"type": "codex"}}
	if _, err := manager.Register(context.Background(), auth); err != nil {
		t.Fatal(err)
	}
	h := NewHandlerWithoutConfigFilePath(&config.Config{AuthDir: t.TempDir()}, manager)
	patch := func(raw string, handler func(*gin.Context)) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(raw))
		ctx.Request.Header.Set("Content-Type", "application/json")
		handler(ctx)
		return rec
	}
	rec := patch(`{"name":"policy.json","error_policy":{},"force_fast":true,"force_ultrafast":true}`, h.PatchAuthFileFields)
	if rec.Code != 200 {
		t.Fatalf("patch=%d %s", rec.Code, rec.Body.String())
	}
	manager.MarkResult(context.Background(), coreauth.Result{AuthID: auth.ID, Model: "model", Error: &coreauth.Error{HTTPStatus: 503}})
	rec = patch(`{}`, h.GetAutomaticallyDisabledCredentials)
	var result struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 {
		t.Fatalf("list=%s", rec.Body.String())
	}
	rec = patch(`{"id":"policy.json"}`, h.ReenableAutomaticallyDisabledCredential)
	if rec.Code != 200 {
		t.Fatalf("reenable=%d %s", rec.Code, rec.Body.String())
	}
	got, _ := manager.GetByID(auth.ID)
	if got.Disabled {
		t.Fatal("still disabled")
	}
	rec = patch(`{"name":"policy.json","error_policy":{"cooldown-status-codes":[200]}}`, h.PatchAuthFileFields)
	if rec.Code != 400 {
		t.Fatalf("invalid policy accepted: %d", rec.Code)
	}
	got, _ = manager.GetByID(auth.ID)
	if got.Metadata["force_fast"] != true {
		t.Fatal("tier setting lost")
	}
}
