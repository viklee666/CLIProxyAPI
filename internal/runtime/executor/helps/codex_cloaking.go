package helps

import (
	"net/http"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

// CodexCloakingEnabled resolves credential policies before the global default.
// The positive codex-cloaking spelling wins over the older disable override.
func CodexCloakingEnabled(cfg *config.Config, auth *cliproxyauth.Auth) bool {
	enabled, _ := CodexCloakingPolicy(cfg, auth, nil)
	return enabled
}

// CodexCloakingPolicy reports whether to force a profile or bypass even the
// configured defaults for a recognized downstream client. Credential rules win.
func CodexCloakingPolicy(cfg *config.Config, auth *cliproxyauth.Auth, client http.Header) (force, bypass bool) {
	if auth != nil && auth.AuthKind() == cliproxyauth.AuthKindAPIKey && cfg != nil {
		cfg = cfg.ForAPIKey()
	}
	if auth != nil {
		for _, key := range []string{"codex_cloaking", "codex-cloaking"} {
			if value, exists := auth.ReadMetadata(key); exists {
				if enabled, ok := cliproxyauth.ParseCredentialBool(value); ok {
					// Explicit opt-out must also bypass inherited OAuth header defaults.
					return enabled, !enabled
				}
			}
		}
		if disabled, ok := cliproxyauth.ParseCredentialBool(auth.ReadAttribute(cliproxyauth.AttributeCodexDisableCloaking)); ok && auth.AuthKind() == cliproxyauth.AuthKindAPIKey {
			return !disabled, disabled
		}
		if entry := resolveCodexKeyConfigForAuth(cfg, auth); entry != nil {
			if entry.CodexCloaking != nil {
				return *entry.CodexCloaking, !*entry.CodexCloaking
			}
			if entry.DisableCodexCloaking != nil {
				return !*entry.DisableCodexCloaking, *entry.DisableCodexCloaking
			}
		}
	}
	if cfg == nil || cfg.Codex.DisableCodexCloaking {
		return false, false
	}
	if cfg.Codex.CloakNonCodexOnly && cliproxyauth.IsCodexClientUserAgent(codexFingerprintHeader(client, "User-Agent"), cfg.Client.Codex.ExtraUserAgents...) {
		return false, true
	}
	return true, false
}
