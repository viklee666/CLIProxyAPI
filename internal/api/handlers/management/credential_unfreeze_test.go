package management

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

func TestCredentialUnfreezeClearsAndPersistsAllCooldowns(t *testing.T) {
	for _, source := range []string{"oauth", "provider"} {
		t.Run(source, func(t *testing.T) {
			ctx := context.Background()
			manager := coreauth.NewManager(nil, nil, nil)
			store := coreauth.NewFileCooldownStateStore(t.TempDir())
			if !manager.SwapCooldownStateStore(ctx, store, false) {
				t.Fatal("attach store")
			}
			auth := &coreauth.Auth{ID: "cooling-" + source, Provider: "codex", Status: coreauth.StatusActive, Metadata: map[string]any{"error_policy": &config.CredentialErrorPolicy{}}, ModelStates: map[string]*coreauth.ModelState{"sibling": {Status: coreauth.StatusError, Unavailable: true, NextRetryAfter: time.Now().Add(time.Hour)}}}
			if source == "provider" {
				auth.Attributes = map[string]string{"source": "config:codex[test]", "api_key": "test"}
			}
			registered, err := manager.Register(ctx, auth)
			if err != nil {
				t.Fatal(err)
			}
			manager.MarkResult(ctx, coreauth.Result{AuthID: auth.ID, Model: "model", Error: &coreauth.Error{HTTPStatus: 429}})
			h := NewHandlerWithoutConfigFilePath(&config.Config{}, manager)
			request := func(method, body string, handle func(*gin.Context)) *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(method, "/", strings.NewReader(body))
				c.Request.Header.Set("Content-Type", "application/json")
				handle(c)
				return rec
			}
			rec := request(http.MethodGet, "", h.GetCoolingCredentials)
			var response struct {
				Items []struct {
					AuthIndex string                  `json:"auth_index"`
					Cooldowns []coreauth.CooldownView `json:"cooldowns"`
				} `json:"items"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if len(response.Items) != 1 || response.Items[0].AuthIndex != registered.Index || len(response.Items[0].Cooldowns) != 2 {
				t.Fatalf("list=%s", rec.Body.String())
			}
			rec = request(http.MethodPost, `{"auth_index":"`+registered.Index+`"}`, h.UnfreezeCredential)
			if rec.Code != 200 {
				t.Fatalf("unfreeze=%d %s", rec.Code, rec.Body.String())
			}
			updated, _ := manager.GetByID(auth.ID)
			if updated.Status != coreauth.StatusActive || len(coreauth.CooldownSnapshotForAuth(updated, time.Now())) != 0 {
				t.Fatalf("still cooling: %+v", updated)
			}
			records, err := store.Load(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(records) != 0 {
				t.Fatalf("persisted timers: %+v", records)
			}
			if err := manager.RestoreCooldownStates(ctx); err != nil {
				t.Fatal(err)
			}
			updated, _ = manager.GetByID(auth.ID)
			if updated.Unavailable {
				t.Fatal("restored stale cooldown")
			}
			rec = request(http.MethodGet, "", h.GetCoolingCredentials)
			if !strings.Contains(rec.Body.String(), `"items":[]`) {
				t.Fatalf("stale list: %s", rec.Body.String())
			}
			manager.MarkResult(ctx, coreauth.Result{AuthID: auth.ID, Model: "model", Error: &coreauth.Error{HTTPStatus: 429}})
			updated, _ = manager.GetByID(auth.ID)
			if !updated.Unavailable {
				t.Fatal("unfreeze changed error policy")
			}
		})
	}
}

func TestCredentialUnfreezeRejectsDisabledTenantAndRemote(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		disabled, tenant, home bool
		status                 int
	}{{"disabled", true, false, false, 409}, {"tenant", false, true, false, 404}, {"Home", false, false, true, 409}, {"missing", false, false, false, 404}} {
		t.Run(tc.name, func(t *testing.T) {
			manager := coreauth.NewManager(nil, nil, nil)
			auth := &coreauth.Auth{ID: "guard", Provider: "codex", Disabled: tc.disabled, Status: coreauth.StatusActive, Metadata: map[string]any{}}
			if tc.tenant {
				auth.Attributes = map[string]string{"runtime_only": "true", coreauth.AttributeTenantID: "12"}
			}
			registered, err := manager.Register(context.Background(), auth)
			if err != nil {
				t.Fatal(err)
			}
			if tc.home {
				cfg := &config.Config{}
				cfg.Home.Enabled = true
				manager.SetConfig(cfg)
			}
			index := registered.Index
			if tc.name == "missing" {
				index = "missing"
			}
			h := NewHandlerWithoutConfigFilePath(&config.Config{}, manager)
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"auth_index":"`+index+`"}`))
			c.Request.Header.Set("Content-Type", "application/json")
			h.UnfreezeCredential(c)
			if rec.Code != tc.status {
				t.Fatalf("status=%d want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			got, _ := manager.GetByID(auth.ID)
			if got.Disabled != tc.disabled {
				t.Fatal("unfreeze changed disabled state")
			}
		})
	}
}
