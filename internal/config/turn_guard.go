package config

import (
	"encoding/json"
	"fmt"

	"gopkg.in/yaml.v3"
)

// TurnGuardConfig belongs to one provider entry. Zero thresholds disable their respective triggers.
type TurnGuardConfig struct {
	Enabled         bool   `yaml:"enabled" json:"enabled"`
	Mode            string `yaml:"mode,omitempty" json:"mode,omitempty"`
	MaxTurns        int    `yaml:"max-turns,omitempty" json:"max-turns,omitempty"`
	KeepRecentTurns int    `yaml:"keep-recent-turns,omitempty" json:"keep-recent-turns,omitempty"`
	TokenBudget     int    `yaml:"token-budget,omitempty" json:"token-budget,omitempty"`
	FoldStep        int    `yaml:"fold-step,omitempty" json:"fold-step,omitempty"`
	MaxDigestChars  int    `yaml:"max-digest-chars,omitempty" json:"max-digest-chars,omitempty"`
	RotateCacheKey  bool   `yaml:"rotate-cache-key,omitempty" json:"rotate-cache-key,omitempty"`
	LogCompactions  bool   `yaml:"log-compactions,omitempty" json:"log-compactions,omitempty"`
}

func (g *TurnGuardConfig) UnmarshalJSON(data []byte) error {
	type plain TurnGuardConfig
	if err := json.Unmarshal(data, (*plain)(g)); err != nil {
		return err
	}
	return g.Validate()
}

func (g *TurnGuardConfig) UnmarshalYAML(node *yaml.Node) error {
	type plain TurnGuardConfig
	if err := node.Decode((*plain)(g)); err != nil {
		return err
	}
	return g.Validate()
}

func (g TurnGuardConfig) Validate() error {
	if g.Mode != "" && g.Mode != "checkpoint" && g.Mode != "handoff" {
		return fmt.Errorf("turn-guard: unknown mode %q", g.Mode)
	}
	if g.MaxTurns < 0 || g.KeepRecentTurns < 0 || g.TokenBudget < 0 || g.FoldStep < 0 || g.MaxDigestChars < 0 {
		return fmt.Errorf("turn-guard: values must be non-negative")
	}
	if !g.Enabled {
		return nil
	}
	if g.MaxTurns == 0 && g.TokenBudget == 0 {
		return fmt.Errorf("turn-guard: set max-turns or token-budget")
	}
	if g.MaxTurns > 0 && g.MaxTurns <= max(1, g.KeepRecentTurns) {
		return fmt.Errorf("turn-guard: max-turns must exceed the number of retained turns (at least one)")
	}
	if g.MaxDigestChars > 0 && g.MaxDigestChars < 128 {
		return fmt.Errorf("turn-guard: max-digest-chars must be at least 128")
	}
	return nil
}
