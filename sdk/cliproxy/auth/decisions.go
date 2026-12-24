package auth

import (
	"strings"

	internalconfig "github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

// ResolveDecisionsAPIKeyConfig resolves only entries with the credential's
// native protocol, even when another protocol uses the same URL and API key.
func ResolveDecisionsAPIKeyConfig(cfg *internalconfig.Config, auth *Auth) *internalconfig.DecisionsKey {
	if cfg == nil || auth == nil {
		return nil
	}
	if entry := ResolveAPIKeyConfig(cfg.DecisionsKey, auth); entry != nil && entry.Provider() == strings.ToLower(auth.Provider) {
		return entry
	}
	var candidates []internalconfig.DecisionsKey
	for _, entry := range cfg.DecisionsKey {
		if entry.Provider() == strings.ToLower(strings.TrimSpace(auth.Provider)) {
			candidates = append(candidates, entry)
		}
	}
	// The original index refers to the full collection, not the filtered slice.
	filteredAuth := auth.Clone()
	delete(filteredAuth.Attributes, AttributeConfigIndex)
	return ResolveAPIKeyConfig(candidates, filteredAuth)
}
