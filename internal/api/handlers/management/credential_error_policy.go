package management

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

// GetCoolingCredentials includes both credential-wide and per-model local cooldowns.
func (h *Handler) GetCoolingCredentials(c *gin.Context) {
	if h.authManager == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "auth manager unavailable"})
		return
	}
	items := make([]gin.H, 0)
	if !h.authManager.HomeEnabled() {
		now := time.Now()
		for _, auth := range h.authManager.List() {
			if auth == nil || auth.Disabled || auth.Status == coreauth.StatusDisabled || isTenantRuntimeAuth(auth) {
				continue
			}
			cooldowns := coreauth.CooldownSnapshotForAuth(auth, now)
			if len(cooldowns) == 0 {
				continue
			}
			name := auth.Label
			if name == "" {
				name = auth.FileName
			}
			items = append(items, gin.H{"auth_index": auth.EnsureIndex(), "name": name, "provider": auth.Provider, "cooldowns": cooldowns})
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// UnfreezeCredential clears all local cooldowns without enabling a disabled credential.
func (h *Handler) UnfreezeCredential(c *gin.Context) {
	if h.authManager == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "auth manager unavailable"})
		return
	}
	var body struct {
		AuthIndex string `json:"auth_index"`
	}
	if errBind := c.ShouldBindJSON(&body); errBind != nil || strings.TrimSpace(body.AuthIndex) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "auth_index is required"})
		return
	}
	auth := h.authByIndex(strings.TrimSpace(body.AuthIndex))
	if auth == nil || isTenantRuntimeAuth(auth) {
		c.JSON(http.StatusNotFound, gin.H{"error": "credential not found"})
		return
	}
	if h.authManager.HomeEnabled() {
		c.JSON(http.StatusConflict, gin.H{"error": "cooldown is managed by Home"})
		return
	}
	if auth.Disabled || auth.Status == coreauth.StatusDisabled {
		c.JSON(http.StatusConflict, gin.H{"error": "credential is disabled; re-enable it first"})
		return
	}
	updated, _, errReset := h.authManager.ResetCooldowns(c.Request.Context(), auth.ID)
	if errReset != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": errReset.Error()})
		return
	}
	if updated == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "credential not found"})
		return
	}
	h.invalidateAuthFileCandidateCatalog()
	c.JSON(http.StatusOK, gin.H{"status": "ok", "auth_index": updated.Index})
}

func (h *Handler) GetAutomaticallyDisabledCredentials(c *gin.Context) {
	items := make([]gin.H, 0)
	if h.authManager != nil {
		for _, auth := range h.authManager.List() {
			if auth == nil || !auth.Disabled || auth.Metadata["automatic_error_disable"] != true || isTenantRuntimeAuth(auth) {
				continue
			}
			items = append(items, gin.H{"id": auth.ID, "auth_index": auth.Index, "name": auth.Label, "provider": auth.Provider, "reason": auth.StatusMessage})
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *Handler) ReenableAutomaticallyDisabledCredential(c *gin.Context) {
	var body struct {
		ID string `json:"id"`
	}
	if errBind := c.ShouldBindJSON(&body); errBind != nil || body.ID == "" {
		c.JSON(400, gin.H{"error": "id is required"})
		return
	}
	if h.authManager == nil {
		c.JSON(503, gin.H{"error": "auth manager unavailable"})
		return
	}
	auth, ok := h.authManager.GetByID(body.ID)
	if !ok || isTenantRuntimeAuth(auth) {
		c.JSON(404, gin.H{"error": "credential not found"})
		return
	}
	if !auth.Disabled || auth.Metadata["automatic_error_disable"] != true {
		c.JSON(409, gin.H{"error": "credential is not automatically disabled"})
		return
	}
	applyAuthDisabledState(auth, false)
	updated, errUpdate := h.authManager.Update(c.Request.Context(), auth)
	if errUpdate != nil {
		c.JSON(500, gin.H{"error": errUpdate.Error()})
		return
	}
	if errHook := h.invokePostAuthPersistHooks(c.Request.Context(), []*coreauth.Auth{updated}); errHook != nil {
		c.JSON(500, gin.H{"error": errHook.Error()})
		return
	}
	h.invalidateAuthFileCandidateCatalog()
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

type credentialPolicyPatch struct {
	TurnGuard   json.RawMessage `json:"turn-guard"`
	ErrorPolicy json.RawMessage `json:"error-policy"`
}

func (patch credentialPolicyPatch) apply(c *gin.Context, target **config.CredentialErrorPolicy, guard **config.TurnGuardConfig) bool {
	if len(patch.TurnGuard) != 0 {
		var value *config.TurnGuardConfig
		if err := json.Unmarshal(patch.TurnGuard, &value); err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return false
		}
		*guard = value
	}
	if len(patch.ErrorPolicy) == 0 {
		return true
	}
	var policy *config.CredentialErrorPolicy
	if errDecode := json.Unmarshal(patch.ErrorPolicy, &policy); errDecode != nil {
		c.JSON(400, gin.H{"error": errDecode.Error()})
		return false
	}
	if errValidate := policy.Validate(); errValidate != nil {
		c.JSON(400, gin.H{"error": errValidate.Error()})
		return false
	}
	*target = policy
	return true
}
