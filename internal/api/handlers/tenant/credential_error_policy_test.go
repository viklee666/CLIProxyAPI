package tenant

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	tenantservice "github.com/router-for-me/CLIProxyAPI/v7/internal/tenant"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

func TestTenantCredentialErrorPolicyRuntimeStatusAndReenableIsolation(t *testing.T) {
	_, tenants, groups := newTenantTestEngine(t)
	ctx := context.Background()
	owner, _, err := tenants.Create(ctx, tenantservice.CreateInput{DisplayName: "policy-owner", Password: "policy-owner-password"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = tenants.Create(ctx, tenantservice.CreateInput{DisplayName: "policy-other", Password: "policy-other-password"})
	if err != nil {
		t.Fatal(err)
	}
	manager := coreauth.NewManager(nil, nil, nil)
	syncAuths := func(ctx context.Context) error {
		auths, err := tenants.SynthesizeAuths(ctx)
		if err != nil {
			return err
		}
		for _, auth := range auths {
			if _, ok := manager.GetByID(auth.ID); ok {
				_, err = manager.Update(coreauth.WithSkipPersist(ctx), auth)
			} else {
				_, err = manager.Register(ctx, auth)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	engine := gin.New()
	NewHandler(tenants, groups, syncAuths, manager).Register(engine)
	ownerToken := loginTenant(t, engine, "policy-owner-password")
	otherToken := loginTenant(t, engine, "policy-other-password")
	response := tenantRequest(t, engine, http.MethodPost, "/v0/tenant/providers", ownerToken, map[string]any{"channel": "codex", "name": "policy", "api_key": "test-key", "base_url": "https://example.com", "extra": map[string]any{"error_policy": map[string]any{}, "force_ultrafast": true}})
	if response.Code != 201 {
		t.Fatalf("create=%d %s", response.Code, response.Body.String())
	}
	var provider tenantservice.Provider
	if err := json.Unmarshal(response.Body.Bytes(), &provider); err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprintf("tenant-provider:%d:%d", owner.ID, provider.ID)
	auth, _ := manager.GetByID(id)
	if auth == nil || auth.Metadata["force_ultrafast"] != true {
		t.Fatal("tier not synthesized")
	}
	manager.MarkResult(ctx, coreauth.Result{AuthID: id, Model: "model", Error: &coreauth.Error{HTTPStatus: 429}})
	coolingResponse := tenantRequest(t, engine, http.MethodGet, "/v0/tenant/providers", ownerToken, nil)
	var coolingProviders []tenantservice.Provider
	if err := json.Unmarshal(coolingResponse.Body.Bytes(), &coolingProviders); err != nil {
		t.Fatal(err)
	}
	if len(coolingProviders) != 1 || coolingProviders[0].CooldownUntil == nil {
		t.Fatalf("missing cooldown: %s", coolingResponse.Body.String())
	}
	unfreezePath := "/v0/tenant/providers/" + jsonNumber(provider.ID) + "/unfreeze"
	foreign := tenantRequest(t, engine, http.MethodPost, unfreezePath, otherToken, nil)
	if foreign.Code != http.StatusNotFound {
		t.Fatalf("foreign unfreeze=%d", foreign.Code)
	}
	auth, _ = manager.GetByID(id)
	if !auth.Unavailable {
		t.Fatal("foreign tenant cleared cooldown")
	}
	unfrozen := tenantRequest(t, engine, http.MethodPost, unfreezePath, ownerToken, nil)
	if unfrozen.Code != http.StatusOK {
		t.Fatalf("owner unfreeze=%d %s", unfrozen.Code, unfrozen.Body.String())
	}
	auth, _ = manager.GetByID(id)
	if auth.Unavailable || !auth.NextRetryAfter.IsZero() {
		t.Fatal("owner cooldown retained")
	}
	manager.MarkResult(ctx, coreauth.Result{AuthID: id, Model: "model", Error: &coreauth.Error{HTTPStatus: 503}})
	blocked := tenantRequest(t, engine, http.MethodPost, unfreezePath, ownerToken, nil)
	if blocked.Code != http.StatusConflict {
		t.Fatalf("disabled unfreeze=%d", blocked.Code)
	}
	if err := syncAuths(ctx); err != nil {
		t.Fatal(err)
	}
	response = tenantRequest(t, engine, http.MethodGet, "/v0/tenant/providers", ownerToken, nil)
	var providers []tenantservice.Provider
	if err := json.Unmarshal(response.Body.Bytes(), &providers); err != nil {
		t.Fatal(err)
	}
	if len(providers) != 1 || !providers[0].AutomaticDisabled || !providers[0].Disabled {
		t.Fatalf("runtime status missing: %s", response.Body.String())
	}
	path := "/v0/tenant/providers/" + jsonNumber(provider.ID)
	response = tenantRequest(t, engine, http.MethodPatch, path, otherToken, map[string]any{"disabled": false})
	if response.Code != 404 {
		t.Fatalf("cross tenant status=%d", response.Code)
	}
	auth, _ = manager.GetByID(id)
	if !auth.Disabled {
		t.Fatal("foreign tenant reactivated auth")
	}
	response = tenantRequest(t, engine, http.MethodPatch, path, ownerToken, map[string]any{"disabled": false})
	if response.Code != 200 {
		t.Fatalf("reenable=%d %s", response.Code, response.Body.String())
	}
	auth, _ = manager.GetByID(id)
	if auth.Disabled {
		t.Fatal("owner failed to reactivate auth")
	}
}
