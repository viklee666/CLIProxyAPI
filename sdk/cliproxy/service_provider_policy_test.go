package cliproxy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MoeForge/moego/json"
	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/api/handlers/management"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/watcher"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

func TestProviderPolicyReenableRestoresModelDispatch(t *testing.T) {
	ctx := t.Context()
	const model = "test-policy-reenable"
	cfg := &config.Config{CodexKey: []config.CodexKey{{
		APIKey: "test-policy-key", BaseURL: "https://example.invalid/v1",
		Models:      []config.CodexModel{{Name: model}},
		ErrorPolicy: &config.CredentialErrorPolicy{DisableStatusCodes: []int{418}},
	}}}
	manager := coreauth.NewManager(nil, nil, nil)
	manager.SetConfig(cfg)
	manager.SetCooldownStateStore(coreauth.NewFileCooldownStateStore(t.TempDir()))
	service := &Service{cfg: cfg, coreManager: manager}
	service.registerConfigAPIKeyAuths(coreauth.WithSkipPersist(ctx), cfg)
	auths := manager.List()
	if len(auths) != 1 {
		t.Fatalf("expected one config credential, got %d", len(auths))
	}
	id := auths[0].ID
	reg := GlobalModelRegistry()
	t.Cleanup(func() { reg.UnregisterClient(id) })
	if !reg.ClientSupportsModel(id, model) {
		t.Fatal("configured model was not registered")
	}
	manager.MarkResult(ctx, coreauth.Result{AuthID: id, Provider: "codex", Model: model, Error: &coreauth.Error{HTTPStatus: 418}})
	// A config refresh while disabled removes the model from the registry.
	service.registerConfigAPIKeyAuths(coreauth.WithSkipPersist(ctx), cfg)
	disabled, _ := manager.GetByID(id)
	if !disabled.Disabled || reg.ClientSupportsModel(id, model) {
		t.Fatal("policy-disabled credential still has a published model")
	}

	service.watcher = &WatcherWrapper{dispatchPersistedAuth: func(watcher.AuthUpdate) bool {
		t.Error("config credential was dispatched as a persisted auth file")
		return false
	}}
	h := management.NewHandlerWithoutConfigFilePath(cfg, manager)
	h.SetPostAuthPersistHook(service.runtimeAuthSyncHook())
	body, err := json.Marshal(map[string]string{"id": id})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPatch, "/credential-error-policy/reenable", bytes.NewReader(body))
	h.ReenableAutomaticallyDisabledCredential(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("re-enable failed: %d %s", rec.Code, rec.Body.String())
	}
	if !reg.ClientSupportsModel(id, model) {
		t.Fatal("re-enable did not republish the configured model")
	}
	if errRestore := manager.RestoreCooldownStates(ctx); errRestore != nil {
		t.Fatal(errRestore)
	}
	manager.RegisterExecutor(&syncTestExecutor{})
	resp, errExec := manager.Execute(ctx, []string{"codex"}, cliproxyexecutor.Request{Model: model}, cliproxyexecutor.Options{})
	if errExec != nil || string(resp.Payload) != id {
		t.Fatalf("first request after re-enable: selected=%q, error=%v", resp.Payload, errExec)
	}
}
