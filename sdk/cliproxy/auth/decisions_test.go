package auth

import (
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func TestDecisionsConfigResolutionFiltersProtocolBeforeFallback(t *testing.T) {
	cfg := &config.Config{DecisionsKey: []config.DecisionsKey{
		{Protocol: "openai", GeminiKey: config.GeminiKey{APIKey: "shared-key", BaseURL: "http://localhost/second"}},
		{Protocol: "typesafe", GeminiKey: config.GeminiKey{APIKey: "shared-key", BaseURL: "http://localhost/first"}},
		{Protocol: "typesafe", GeminiKey: config.GeminiKey{APIKey: "shared-key", BaseURL: "http://localhost/second", Models: []config.GeminiModel{{Name: "correct-model"}}}},
	}}
	auth := &Auth{Provider: "decisions-typesafe", Attributes: map[string]string{"api_key": "shared-key", "base_url": "http://localhost/second"}}
	entry := ResolveDecisionsAPIKeyConfig(cfg, auth)
	if entry == nil || len(entry.Models) != 1 || entry.Models[0].Name != "correct-model" {
		t.Fatalf("resolved wrong credential: %+v", entry)
	}
}
