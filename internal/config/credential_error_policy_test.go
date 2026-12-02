package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestCredentialErrorPolicyRoundTrip(t *testing.T) {
	for _, input := range []string{`{}`, `{"cooldown-status-codes":[],"disable-status-codes":[]}`, `{"cooldown-status-codes":[418,429],"cooldown-seconds":75,"disable-status-codes":[401]}`, `{"cooldown-enabled":true,"disable-enabled":false}`, `{"cooldown-enabled":false,"disable-enabled":true}`, `{"cooldown-enabled":false,"disable-enabled":false,"cooldown-status-codes":[418],"disable-status-codes":[402],"cooldown-seconds":90}`} {
		t.Run(input, func(t *testing.T) {
			var policy CredentialErrorPolicy
			if err := json.Unmarshal([]byte(input), &policy); err != nil {
				t.Fatal(err)
			}
			raw, err := yaml.Marshal(&policy)
			if err != nil {
				t.Fatal(err)
			}
			var restored CredentialErrorPolicy
			if err := yaml.Unmarshal(raw, &restored); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(policy, restored) {
				t.Fatalf("roundtrip changed policy: %#v -> %s -> %#v", policy, raw, restored)
			}
			if restored.CooldownDurationSeconds() <= 0 {
				t.Fatal("invalid duration")
			}
		})
	}
}

func TestCredentialErrorPolicyConfigSavePreservesEmptyAndDefaultLists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("codex-api-key:\n  - api-key: test\n    base-url: https://example.com\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{CodexKey: []CodexKey{{APIKey: "test", BaseURL: "https://example.com"}}}
	on, off := true, false
	for _, policy := range []*CredentialErrorPolicy{{}, {CooldownStatusCodes: []int{}, DisableStatusCodes: []int{}}, {CooldownStatusCodes: []int{429}, DisableStatusCodes: []int{503}}, {CooldownEnabled: &on, DisableEnabled: &off}, {CooldownEnabled: &off, DisableEnabled: &on}, {CooldownEnabled: &off, DisableEnabled: &off, CooldownStatusCodes: []int{418}, DisableStatusCodes: []int{402}, CooldownSeconds: 90}, {}, nil} {
		cfg.CodexKey[0].ErrorPolicy = policy
		if err := SaveConfigPreserveComments(path, cfg); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var restored Config
		if err := yaml.Unmarshal(raw, &restored); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(restored.CodexKey[0].ErrorPolicy, policy) {
			t.Fatalf("policy %#v saved as %#v", policy, restored.CodexKey[0].ErrorPolicy)
		}
	}
}

func TestCredentialErrorPolicyRejectsInvalidInput(t *testing.T) {
	for _, raw := range []string{`{"cooldown-status-codes":[200]}`, `{"disable-status-codes":[600]}`, `{"cooldown-seconds":-1}`, `{"cooldown-seconds":31536001}`, `{"cooldown-status-codes":[429.1]}`, `{"disable-status-codes":"503"}`, `{"cooldown-enabled":"false"}`, `{"disable-enabled":1}`} {
		var policy CredentialErrorPolicy
		if err := json.Unmarshal([]byte(raw), &policy); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
