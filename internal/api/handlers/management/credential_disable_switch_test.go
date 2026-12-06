package management

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/watcher/synthesizer"
	sdkauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/auth"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

func TestCredentialDisableUsesProviderEnableSwitch(t *testing.T) {
	for _, tc := range []struct {
		name string
		read func(*Handler) *configCredentialStatus
	}{
		{"gemini", func(h *Handler) *configCredentialStatus { return h.geminiKeysWithAuthIndex()[0].CredentialStatus }},
		{"interactions", func(h *Handler) *configCredentialStatus { return h.interactionsKeysWithAuthIndex()[0].CredentialStatus }},
		{"claude", func(h *Handler) *configCredentialStatus { return h.claudeKeysWithAuthIndex()[0].CredentialStatus }},
		{"codex", func(h *Handler) *configCredentialStatus { return h.codexKeysWithAuthIndex()[0].CredentialStatus }},
		{"codex keyless", func(h *Handler) *configCredentialStatus { return h.codexKeysWithAuthIndex()[1].CredentialStatus }},
		{"xai", func(h *Handler) *configCredentialStatus { return h.xaiKeysWithAuthIndex()[0].CredentialStatus }},
		{"meta", func(h *Handler) *configCredentialStatus { return h.metaKeysWithAuthIndex()[0].CredentialStatus }},
		{"vertex", func(h *Handler) *configCredentialStatus { return h.vertexCompatKeysWithAuthIndex()[0].CredentialStatus }},
		{"openai", func(h *Handler) *configCredentialStatus {
			return h.openAICompatibilityWithAuthIndex()[0].APIKeyEntries[0].CredentialStatus
		}},
		{"openai keyless", func(h *Handler) *configCredentialStatus {
			return h.openAICompatibilityWithAuthIndex()[1].CredentialStatus
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			policy := &config.CredentialErrorPolicy{DisableStatusCodes: []int{429}}
			key := config.CodexKey{APIKey: "test", BaseURL: "https://example.com", ProxyURL: "http://localhost:8080", Prefix: "test", Headers: map[string]string{"X-Test": "test"}, ErrorPolicy: policy}
			gemini := config.GeminiKey{APIKey: key.APIKey, BaseURL: key.BaseURL, ProxyURL: key.ProxyURL, Prefix: key.Prefix, Headers: key.Headers, ErrorPolicy: policy}
			cfg := &config.Config{
				GeminiKey: []config.GeminiKey{gemini}, InteractionsKey: []config.GeminiKey{gemini},
				ClaudeKey: []config.ClaudeKey{{APIKey: key.APIKey, BaseURL: key.BaseURL, ProxyURL: key.ProxyURL, Prefix: key.Prefix, Headers: key.Headers, ErrorPolicy: policy}},
				CodexKey:  []config.CodexKey{key, {BaseURL: "https://keyless.example.com", ErrorPolicy: policy}}, XAIKey: []config.XAIKey{key}, MetaKey: []config.MetaKey{key},
				VertexCompatAPIKey: []config.VertexCompatKey{{APIKey: key.APIKey, BaseURL: key.BaseURL, ProxyURL: key.ProxyURL, ErrorPolicy: policy}},
				OpenAICompatibility: []config.OpenAICompatibility{
					{Name: "compat", BaseURL: key.BaseURL, ErrorPolicy: policy, APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "first", ProxyURL: key.ProxyURL}, {APIKey: "second"}}},
					{Name: "keyless", BaseURL: key.BaseURL, ErrorPolicy: policy},
				},
			}
			auths, errSynthesize := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{Config: cfg, IDGenerator: synthesizer.NewStableIDGenerator()})
			if errSynthesize != nil {
				t.Fatal(errSynthesize)
			}
			store := coreauth.NewFileCooldownStateStore(t.TempDir())
			makeManager := func() *coreauth.Manager {
				manager := coreauth.NewManager(nil, nil, nil)
				manager.SetConfig(cfg)
				manager.SetCooldownStateStore(store)
				for _, auth := range auths {
					if _, errRegister := manager.Register(ctx, auth.Clone()); errRegister != nil {
						t.Fatal(errRegister)
					}
				}
				return manager
			}
			manager := makeManager()
			h := &Handler{cfg: cfg, configFilePath: writeTestConfigFile(t), authManager: manager}
			initial := tc.read(h)
			if initial == nil || initial.Disabled {
				t.Fatalf("missing live credential status: %+v", initial)
			}
			manager.MarkResult(ctx, coreauth.Result{AuthID: initial.ID, Model: "first", Error: &coreauth.Error{HTTPStatus: 429, Message: "quota exhausted"}})
			manager.MarkResult(ctx, coreauth.Result{AuthID: initial.ID, Model: "second", Success: true})
			disabled := tc.read(h)
			if disabled == nil || !disabled.Disabled || !strings.Contains(disabled.StatusMessage, "429") {
				t.Fatalf("enable switch did not receive disabled status and HTTP code: %+v", disabled)
			}
			for _, auth := range auths {
				if _, errUpdate := manager.Update(coreauth.WithSkipPersist(ctx), auth.Clone()); errUpdate != nil {
					t.Fatal(errUpdate)
				}
			}
			if status := tc.read(h); !status.Disabled || status.StatusMessage != disabled.StatusMessage {
				t.Fatalf("reload lost disabled switch or reason: %+v", status)
			}
			manager = makeManager()
			if errRestore := manager.RestoreCooldownStates(ctx); errRestore != nil {
				t.Fatal(errRestore)
			}
			h.authManager = manager
			if status := tc.read(h); !status.Disabled || status.StatusMessage != disabled.StatusMessage {
				t.Fatalf("restart lost disabled switch or reason: %+v", status)
			}
			body, _ := json.Marshal(map[string]any{"name": initial.ID, "disabled": false})
			rec := httptest.NewRecorder()
			ginCtx, _ := gin.CreateTestContext(rec)
			ginCtx.Request = httptest.NewRequest(http.MethodPatch, "/auth-files/status", strings.NewReader(string(body)))
			ginCtx.Request.Header.Set("Content-Type", "application/json")
			h.PatchAuthFileStatus(ginCtx)
			if rec.Code != http.StatusOK {
				t.Fatalf("manual enable failed: %d %s", rec.Code, rec.Body.String())
			}
			if status := tc.read(h); status.Disabled || status.StatusMessage != "" {
				t.Fatalf("switch did not re-enable credential: %+v", status)
			}
			records, errLoad := store.Load(ctx)
			if errLoad != nil || len(records) != 0 {
				t.Fatalf("manual enable retained disabled state: %+v, %v", records, errLoad)
			}
			for _, auth := range manager.List() {
				if auth.Disabled || auth.Metadata["automatic_error_disable"] == true || auth.LastError != nil {
					t.Fatalf("unexpected remaining disable state: %+v", auth)
				}
			}
		})
	}
}

func TestCredentialDisableOAuthSwitchPersistsFlagAndReason(t *testing.T) {
	ctx := context.Background()
	authDir := t.TempDir()
	path := filepath.Join(authDir, "policy.json")
	if errWrite := os.WriteFile(path, []byte(`{"type":"codex","error_policy":{}}`), 0o600); errWrite != nil {
		t.Fatal(errWrite)
	}
	cfg := &config.Config{AuthDir: authDir}
	store := sdkauth.NewFileTokenStore()
	store.SetBaseDir(authDir)
	loadManager := func() *coreauth.Manager {
		t.Helper()
		raw, errRead := os.ReadFile(path)
		if errRead != nil {
			t.Fatal(errRead)
		}
		auths, errSynthesize := synthesizer.SynthesizeAuthFile(&synthesizer.SynthesisContext{Config: cfg, AuthDir: authDir}, path, raw)
		if errSynthesize != nil || len(auths) != 1 {
			t.Fatalf("synthesize OAuth: %+v, %v", auths, errSynthesize)
		}
		manager := coreauth.NewManager(store, nil, nil)
		if _, errRegister := manager.Register(coreauth.WithSkipPersist(ctx), auths[0]); errRegister != nil {
			t.Fatal(errRegister)
		}
		return manager
	}
	manager := loadManager()
	auth := manager.List()[0]
	manager.MarkResult(ctx, coreauth.Result{AuthID: auth.ID, Model: "model", Error: &coreauth.Error{HTTPStatus: 503}})
	manager = loadManager()
	auth = manager.List()[0]
	if !auth.Disabled || auth.Status != coreauth.StatusDisabled || !strings.Contains(auth.StatusMessage, "503") {
		t.Fatalf("OAuth reload lost disabled flag or HTTP code: %+v", auth)
	}
	h := &Handler{cfg: cfg, authManager: manager}
	body, _ := json.Marshal(map[string]any{"name": auth.ID, "disabled": false})
	rec := httptest.NewRecorder()
	ginCtx, _ := gin.CreateTestContext(rec)
	ginCtx.Request = httptest.NewRequest(http.MethodPatch, "/auth-files/status", strings.NewReader(string(body)))
	ginCtx.Request.Header.Set("Content-Type", "application/json")
	h.PatchAuthFileStatus(ginCtx)
	if rec.Code != http.StatusOK {
		t.Fatalf("OAuth manual enable: %d %s", rec.Code, rec.Body.String())
	}
	manager = loadManager()
	auth = manager.List()[0]
	if auth.Disabled || auth.StatusMessage != "" || auth.Metadata["automatic_error_disable"] != nil || auth.Metadata["automatic_error_disable_reason"] != nil {
		t.Fatalf("OAuth manual enable did not persist: %+v", auth)
	}
}
