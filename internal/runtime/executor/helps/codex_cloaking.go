package helps

import (
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

// CodexCloakingEnabled resolves an explicit credential policy before the global default.
func CodexCloakingEnabled(cfg *config.Config, auth *cliproxyauth.Auth) bool {
	if auth != nil {
		for _, key := range []string{"codex_cloaking", "codex-cloaking"} {
			if value, exists := auth.ReadMetadata(key); exists {
				if enabled, ok := value.(bool); ok {
					return enabled
				}
			}
		}
	}
	return cfg != nil && !cfg.Codex.DisableCodexCloaking
}
