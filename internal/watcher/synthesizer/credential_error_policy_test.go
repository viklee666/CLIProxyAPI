package synthesizer

import (
	"encoding/json"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
)

func TestCredentialErrorPolicySynthesisEveryProvider(t *testing.T) {
	on, off := true, false
	policy := &config.CredentialErrorPolicy{CooldownEnabled: &on, DisableEnabled: &off, CooldownStatusCodes: []int{418}, CooldownSeconds: 90, DisableStatusCodes: []int{403}}
	override := &config.CredentialErrorPolicy{CooldownEnabled: &off, DisableEnabled: &on, CooldownStatusCodes: []int{429}, DisableStatusCodes: []int{401}}
	cfg := &config.Config{
		GeminiKey:           []config.GeminiKey{{APIKey: "test", ErrorPolicy: policy}},
		InteractionsKey:     []config.GeminiKey{{APIKey: "test", ErrorPolicy: policy}},
		ClaudeKey:           []config.ClaudeKey{{APIKey: "test", ErrorPolicy: policy}},
		CodexKey:            []config.CodexKey{{APIKey: "test", ErrorPolicy: policy, ForceFast: true, ForceUltrafast: true}},
		XAIKey:              []config.XAIKey{{APIKey: "test", ErrorPolicy: policy}},
		MetaKey:             []config.MetaKey{{APIKey: "test", ErrorPolicy: policy}},
		VertexCompatAPIKey:  []config.VertexCompatKey{{APIKey: "test", ErrorPolicy: policy}},
		OpenAICompatibility: []config.OpenAICompatibility{{Name: "compat", BaseURL: "https://example.com", ErrorPolicy: policy, APIKeyEntries: []config.OpenAICompatibilityAPIKey{{APIKey: "inherit"}, {APIKey: "override", ErrorPolicy: override}}}, {Name: "keyless", BaseURL: "https://example.com", ErrorPolicy: policy}},
	}
	auths, err := NewConfigSynthesizer().Synthesize(&SynthesisContext{Config: cfg, IDGenerator: NewStableIDGenerator()})
	if err != nil {
		t.Fatal(err)
	}
	if len(auths) != 10 {
		t.Fatalf("auth count=%d", len(auths))
	}
	for _, auth := range auths {
		want := policy
		if auth.Attributes["api_key"] == "override" {
			want = override
		}
		gotJSON, err := json.Marshal(auth.Metadata["error_policy"])
		if err != nil {
			t.Fatal(err)
		}
		wantJSON, _ := json.Marshal(want)
		if string(gotJSON) != string(wantJSON) {
			t.Errorf("%s policy=%s, want %s", auth.Provider, gotJSON, wantJSON)
		}
		if auth.Provider == "codex" && (auth.Metadata["force_fast"] != true || auth.Metadata["force_ultrafast"] != true) {
			t.Fatal("missing codex tier settings")
		}
	}
}
