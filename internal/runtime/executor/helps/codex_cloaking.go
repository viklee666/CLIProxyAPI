package helps

import (
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

// CodexCloakingEnabled resolves credential policies before the global default.
// The positive codex-cloaking spelling wins over the older disable override.
func CodexCloakingEnabled(cfg *config.Config, auth *cliproxyauth.Auth) bool {
	if auth != nil && auth.AuthKind() == cliproxyauth.AuthKindAPIKey && cfg != nil {
		cfg = cfg.ForAPIKey()
	}
	if auth != nil {
		for _, key := range []string{"codex_cloaking", "codex-cloaking"} {
			if value, exists := auth.ReadMetadata(key); exists {
				if enabled, ok := cliproxyauth.ParseCredentialBool(value); ok {
					return enabled
				}
			}
		}
		if disabled, ok := cliproxyauth.ParseCredentialBool(auth.ReadAttribute(cliproxyauth.AttributeCodexDisableCloaking)); ok && auth.AuthKind() == cliproxyauth.AuthKindAPIKey {
			return !disabled
		}
		if entry := resolveCodexKeyConfigForAuth(cfg, auth); entry != nil {
			if entry.CodexCloaking != nil {
				return *entry.CodexCloaking
			}
			if entry.DisableCodexCloaking != nil {
				return !*entry.DisableCodexCloaking
			}
		}
	}
	return cfg != nil && !cfg.Codex.DisableCodexCloaking
}
