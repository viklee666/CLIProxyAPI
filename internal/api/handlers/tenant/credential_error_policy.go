package tenant

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	tenantservice "github.com/router-for-me/CLIProxyAPI/v7/internal/tenant"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

// UnfreezeProvider checks tenant ownership before resetting local routing cooldowns.
func (h *Handler) UnfreezeProvider(c *gin.Context) {
	tenantID, ok := tenantID(c)
	if !ok {
		return
	}
	id, valid := providerID(c)
	if !valid {
		return
	}
	provider, errGet := h.tenants.GetProvider(c.Request.Context(), tenantID, id)
	if errGet != nil {
		writeTenantError(c, errGet)
		return
	}
	if h.authManager == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "auth manager unavailable"})
		return
	}
	auth := h.providerRuntimeAuth(provider)
	if auth == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "credential not found"})
		return
	}
	if provider.Disabled || auth.Disabled || auth.Status == coreauth.StatusDisabled {
		c.JSON(http.StatusConflict, gin.H{"error": "credential is disabled; re-enable it first"})
		return
	}
	updated, _, errReset := h.authManager.ResetQuota(c.Request.Context(), auth.ID)
	if errReset != nil {
		writeTenantError(c, errReset)
		return
	}
	if updated == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "credential not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *Handler) providerRuntimeAuth(provider tenantservice.Provider) *coreauth.Auth {
	if h.authManager == nil {
		return nil
	}
	auth, ok := h.authManager.GetByID(fmt.Sprintf("tenant-provider:%d:%d", provider.TenantID, provider.ID))
	if !ok || auth.Attributes[coreauth.AttributeTenantID] != strconv.FormatInt(provider.TenantID, 10) {
		return nil
	}
	return auth
}

func (h *Handler) applyProviderRuntimeStatus(provider *tenantservice.Provider) {
	auth := h.providerRuntimeAuth(*provider)
	if auth == nil {
		return
	}
	if !auth.Disabled && auth.Status != coreauth.StatusDisabled {
		for _, cooldown := range coreauth.CooldownSnapshotForAuth(auth, time.Now()) {
			if provider.CooldownUntil == nil || cooldown.RetryAt.After(*provider.CooldownUntil) {
				retryAt := cooldown.RetryAt
				provider.CooldownUntil = &retryAt
			}
		}
	}
	if auth.Disabled && auth.Metadata["automatic_error_disable"] == true {
		provider.Disabled = true
		provider.AutomaticDisabled = true
		provider.DisableReason = auth.StatusMessage
	}
}
