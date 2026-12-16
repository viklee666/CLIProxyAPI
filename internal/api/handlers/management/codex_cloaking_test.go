package management

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/watcher/synthesizer"
	fileauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/auth"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

func TestPatchCodexCloakingPersistsAndClearsOverride(t *testing.T) {
	cfg := &config.Config{CodexKey: []config.CodexKey{{APIKey: "key", BaseURL: "https://example.com"}}}
	path := writeTestConfigFile(t)
	h := &Handler{cfg: cfg, configFilePath: path}
	for _, raw := range []string{"false", "true", "null", "false"} {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodPatch, "/v0/management/codex-api-key", strings.NewReader(fmt.Sprintf(`{"index":0,"value":{"codex-cloaking":%s}}`, raw)))
		ctx.Request.Header.Set("Content-Type", "application/json")
		h.PatchCodexKey(ctx)
		if rec.Code != http.StatusOK {
			t.Fatalf("patch %s: %d %s", raw, rec.Code, rec.Body.String())
		}
		loaded, errLoad := config.LoadConfig(path)
		if errLoad != nil {
			t.Fatal(errLoad)
		}
		value := loaded.CodexKey[0].CodexCloaking
		if raw == "null" {
			if value != nil {
				t.Fatal("cleared override reappeared after reload")
			}
		} else if value == nil || *value != (raw == "true") {
			t.Fatalf("persisted override = %v, want %s", value, raw)
		}
	}
}

func TestPatchAuthFileCodexCloaking(t *testing.T) {
	authDir := t.TempDir()
	store := fileauth.NewFileTokenStore()
	store.SetBaseDir(authDir)
	manager := coreauth.NewManager(store, nil, nil)
	if _, errRegister := manager.Register(context.Background(), &coreauth.Auth{
		ID: "codex.json", FileName: "codex.json", Provider: "codex",
		Metadata: map[string]any{"type": "codex", "refresh_token": "keep"},
	}); errRegister != nil {
		t.Fatal(errRegister)
	}
	h := NewHandlerWithoutConfigFilePath(&config.Config{AuthDir: authDir}, manager)
	for _, raw := range []string{"true", "false", "null"} {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodPatch, "/v0/management/auth-files/fields", strings.NewReader(fmt.Sprintf(`{"name":"codex.json","codex-cloaking":%s}`, raw)))
		ctx.Request.Header.Set("Content-Type", "application/json")
		h.PatchAuthFileFields(ctx)
		if rec.Code != http.StatusOK {
			t.Fatalf("patch %s: %d %s", raw, rec.Code, rec.Body.String())
		}
		updated, _ := manager.GetByID("codex.json")
		value, exists := updated.Metadata["codex_cloaking"]
		if raw == "null" {
			if exists {
				t.Fatal("cleared override remains")
			}
		} else if value != (raw == "true") {
			t.Fatalf("override = %v, want %s", value, raw)
		}
		if updated.Metadata["refresh_token"] != "keep" {
			t.Fatal("patch changed token metadata")
		}
		data, errRead := os.ReadFile(filepath.Join(authDir, "codex.json"))
		if errRead != nil {
			t.Fatal(errRead)
		}
		var persisted map[string]any
		if errDecode := json.Unmarshal(data, &persisted); errDecode != nil {
			t.Fatal(errDecode)
		}
		if persisted["codex_cloaking"] != value {
			t.Fatalf("persisted policy = %v, runtime = %v", persisted["codex_cloaking"], value)
		}
		auths, errSynthesize := synthesizer.NewFileSynthesizer().Synthesize(&synthesizer.SynthesisContext{
			Config: h.cfg, AuthDir: authDir, IDGenerator: synthesizer.NewStableIDGenerator(),
		})
		if errSynthesize != nil || len(auths) != 1 || auths[0].Metadata["codex_cloaking"] != value {
			t.Fatalf("reloaded credential policy mismatch: %v, %v", auths, errSynthesize)
		}
	}
	for _, field := range []string{"codex_cloaking", "codex-cloaking", "codex_cloaking.value"} {
		if _, errNormalize := normalizeAuthFilePatchFields(map[string]json.RawMessage{field: json.RawMessage(`"false"`)}); errNormalize == nil {
			t.Fatalf("accepted invalid policy at %s", field)
		}
	}
}
