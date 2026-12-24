package config

import (
	"fmt"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/decisions"
)

// DecisionsKey configures one native decision credential. Protocol selects the
// wire format independently of its custom BaseURL and configured model aliases.
type DecisionsKey struct {
	GeminiKey `yaml:",inline"`
	Protocol  string `yaml:"protocol" json:"protocol"`
	AuthType  string `yaml:"auth-type,omitempty" json:"auth-type,omitempty"`
}

func (k DecisionsKey) Provider() string { return decisions.Provider(k.Protocol) }
func (k DecisionsKey) IDKind() string   { return k.Provider() + ":apikey" }

func (k *DecisionsKey) Normalize() error {
	protocol, errProtocol := decisions.NormalizeProtocol(k.Protocol)
	if errProtocol != nil {
		return errProtocol
	}
	k.Protocol = protocol
	k.AuthType = strings.ToLower(strings.TrimSpace(k.AuthType))
	if k.AuthType != "" && k.AuthType != "bearer" && (protocol != decisions.Gemini || k.AuthType != "api-key") {
		return fmt.Errorf("auth-type must be bearer, or api-key for Gemini Decisions")
	}
	k.APIKey = strings.TrimSpace(k.APIKey)
	k.BaseURL = strings.TrimSpace(k.BaseURL)
	k.Name = strings.TrimSpace(k.Name)
	k.Prefix = normalizeModelPrefix(k.Prefix)
	k.ProxyURL = strings.TrimSpace(k.ProxyURL)
	k.Headers = NormalizeHeaders(k.Headers)
	k.ExcludedModels = NormalizeExcludedModels(k.ExcludedModels)
	if k.APIKey == "" {
		return fmt.Errorf("decisions api-key is required")
	}
	if _, errEndpoint := decisions.Endpoint(k.BaseURL, protocol); errEndpoint != nil {
		return errEndpoint
	}
	if errLimits := k.RequestLimits.Validate(); errLimits != nil {
		return errLimits
	}
	if errWeight := ValidateCredentialWeight(k.Weight); errWeight != nil {
		return errWeight
	}
	return nil
}

func (cfg *Config) NormalizeDecisionsKeys() error {
	if cfg == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(cfg.DecisionsKey))
	out := make([]DecisionsKey, 0, len(cfg.DecisionsKey))
	for i, entry := range cfg.DecisionsKey {
		if errNormalize := entry.Normalize(); errNormalize != nil {
			return fmt.Errorf("decisions-api-key[%d]: %w", i, errNormalize)
		}
		identity := entry.Protocol + "\x00" + formatGeminiKeyDedupID(entry.GeminiKey)
		if _, exists := seen[identity]; exists {
			continue
		}
		seen[identity] = struct{}{}
		out = append(out, entry)
	}
	cfg.DecisionsKey = out
	return nil
}
