package config

import (
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"
)

// CredentialErrorPolicy controls credential-wide handling of upstream HTTP errors.
// Nil code lists use defaults; explicit empty lists disable the corresponding action.
// Optional enable flags allow each action to be switched off without losing its settings.
type CredentialErrorPolicy struct {
	CooldownEnabled     *bool `yaml:"cooldown-enabled,omitempty" json:"cooldown-enabled,omitempty"`
	DisableEnabled      *bool `yaml:"disable-enabled,omitempty" json:"disable-enabled,omitempty"`
	CooldownStatusCodes []int `yaml:"cooldown-status-codes" json:"cooldown-status-codes"`
	CooldownSeconds     int   `yaml:"cooldown-seconds,omitempty" json:"cooldown-seconds,omitempty"`
	DisableStatusCodes  []int `yaml:"disable-status-codes" json:"disable-status-codes"`
}

func (p *CredentialErrorPolicy) UnmarshalJSON(data []byte) error {
	type plain CredentialErrorPolicy
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	*p = CredentialErrorPolicy(value)
	return p.Validate()
}

func (p CredentialErrorPolicy) MarshalYAML() (any, error) {
	value := make(map[string]any)
	if p.CooldownEnabled != nil {
		value["cooldown-enabled"] = *p.CooldownEnabled
	}
	if p.DisableEnabled != nil {
		value["disable-enabled"] = *p.DisableEnabled
	}
	if p.CooldownStatusCodes != nil {
		value["cooldown-status-codes"] = p.CooldownStatusCodes
	}
	if p.DisableStatusCodes != nil {
		value["disable-status-codes"] = p.DisableStatusCodes
	}
	if p.CooldownSeconds != 0 {
		value["cooldown-seconds"] = p.CooldownSeconds
	}
	return value, nil
}

func (p *CredentialErrorPolicy) UnmarshalYAML(node *yaml.Node) error {
	type plain CredentialErrorPolicy
	var value plain
	if err := node.Decode(&value); err != nil {
		return err
	}
	*p = CredentialErrorPolicy(value)
	return p.Validate()
}

func (p *CredentialErrorPolicy) Validate() error {
	if p == nil {
		return nil
	}
	if p.CooldownSeconds < 0 || p.CooldownSeconds > 31536000 {
		return fmt.Errorf("cooldown-seconds must be between 0 and 31536000 (0 uses 600)")
	}
	for _, codes := range [][]int{p.CooldownStatusCodes, p.DisableStatusCodes} {
		for _, code := range codes {
			if code < 400 || code > 599 {
				return fmt.Errorf("error policy status code %d must be between 400 and 599", code)
			}
		}
	}
	return nil
}

func (p *CredentialErrorPolicy) CooldownCodes() []int {
	if p != nil && p.CooldownEnabled != nil && !*p.CooldownEnabled {
		return nil
	}
	if p != nil && p.CooldownStatusCodes != nil {
		return p.CooldownStatusCodes
	}
	return []int{401, 404, 408, 429, 500, 502, 504, 520, 521, 522, 523, 524, 525, 526}
}

func (p *CredentialErrorPolicy) DisableCodes() []int {
	if p != nil && p.DisableEnabled != nil && !*p.DisableEnabled {
		return nil
	}
	if p != nil && p.DisableStatusCodes != nil {
		return p.DisableStatusCodes
	}
	return []int{503, 403, 402}
}

func (p *CredentialErrorPolicy) CooldownDurationSeconds() int {
	if p != nil && p.CooldownSeconds > 0 {
		return p.CooldownSeconds
	}
	return 600
}
