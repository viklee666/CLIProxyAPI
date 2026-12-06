package auth

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
)

const (
	automaticDisableKey       = "automatic_error_disable"
	automaticDisableReasonKey = "automatic_error_disable_reason"
)

func credentialErrorPolicy(auth *Auth) (*config.CredentialErrorPolicy, error) {
	if auth == nil || auth.Metadata["error_policy"] == nil {
		return nil, nil
	}
	raw, errMarshal := json.Marshal(auth.Metadata["error_policy"])
	if errMarshal != nil {
		return nil, errMarshal
	}
	var policy config.CredentialErrorPolicy
	if errDecode := json.Unmarshal(raw, &policy); errDecode != nil {
		return nil, fmt.Errorf("invalid error_policy: %w", errDecode)
	}
	return &policy, policy.Validate()
}

func ValidateAuthErrorPolicy(auth *Auth) error {
	if auth == nil {
		return nil
	}
	_, err := credentialErrorPolicy(auth)
	if err != nil {
		return err
	}
	for _, key := range []string{"force_fast", "force_ultrafast"} {
		if value := auth.Metadata[key]; value != nil {
			if _, ok := value.(bool); !ok {
				return fmt.Errorf("%s must be a boolean", key)
			}
		}
	}
	return nil
}

// applyCredentialErrorPolicy handles HTTP failures at credential scope. An explicit
// policy takes precedence over legacy status and request-scoped cooldown rules.
func (m *Manager) applyCredentialErrorPolicy(auth *Auth, result Result, now time.Time) bool {
	code := statusCodeFromResult(result.Error)
	if code < 400 || code > 599 || isConnectionLifecycleResultError(result.Error) || isTransientTransportResultError(result.Error) {
		return false
	}
	cfg, _ := m.runtimeConfig.Load().(*config.Config)
	if cfg != nil && cfg.Home.Enabled {
		return false
	}
	policy, errPolicy := credentialErrorPolicy(auth)
	if errPolicy != nil || policy == nil {
		// Credentials without an explicit policy retain the existing scheduler.
		return false
	}
	if slices.Contains(policy.DisableCodes(), code) {
		clearCooldownStateForAuth(auth, now)
		auth.Disabled = true
		auth.Status = StatusDisabled
		auth.LastError = cloneError(result.Error)
		auth.StatusMessage = fmt.Sprintf("automatically disabled after HTTP %d", code)
		if auth.Metadata == nil {
			auth.Metadata = make(map[string]any)
		}
		auth.Metadata["disabled"] = true
		auth.Metadata[automaticDisableKey] = true
		auth.Metadata[automaticDisableReasonKey] = auth.StatusMessage
		return true
	}
	if slices.Contains(policy.CooldownCodes(), code) && !m.cooldownDisabledForAuth(auth) {
		next := now.Add(time.Duration(policy.CooldownDurationSeconds()) * time.Second)
		if auth.NextRetryAfter.After(next) {
			next = auth.NextRetryAfter
		}
		auth.Unavailable = true
		auth.NextRetryAfter = next
		auth.Status = StatusError
		auth.LastError = cloneError(result.Error)
		auth.StatusMessage = fmt.Sprintf("cooling after HTTP %d", code)
		applyCooldownFields(&auth.Quota, QuotaState{Exceeded: true, Reason: "credential_quota", NextRecoverAt: next})
	}
	// An excluded status must not fall through to implicit cooldown rules.
	return true
}

func restoreAutomaticDisableReason(auth *Auth) {
	if !automaticallyDisabled(auth) {
		return
	}
	if reason, ok := auth.Metadata[automaticDisableReasonKey].(string); ok && reason != "" {
		auth.StatusMessage = reason
	}
}

func automaticallyDisabled(auth *Auth) bool {
	return auth != nil && auth.Disabled && auth.Metadata[automaticDisableKey] == true
}
