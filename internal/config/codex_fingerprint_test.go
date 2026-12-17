package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodexFingerprintModeValue(t *testing.T) {
	for input, want := range map[string]string{
		"": CodexFingerprintOff, "off": CodexFingerprintOff, "unknown": CodexFingerprintOff,
		"device": CodexFingerprintDevice, " session ": CodexFingerprintSession, "FULL": CodexFingerprintFull,
	} {
		if got := (CodexConfig{FingerprintMode: input}).FingerprintModeValue(); got != want {
			t.Errorf("FingerprintModeValue(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCodexFingerprintConfigPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if errWrite := os.WriteFile(path, []byte("# preserved\ncodex:\n  identity-confuse: true\n"), 0600); errWrite != nil {
		t.Fatal(errWrite)
	}
	for _, mode := range []string{CodexFingerprintDevice, CodexFingerprintSession, CodexFingerprintFull, CodexFingerprintOff} {
		cfg, errLoad := LoadConfig(path)
		if errLoad != nil {
			t.Fatal(errLoad)
		}
		cfg.Codex.FingerprintMode = mode
		if errSave := SaveConfigPreserveComments(path, cfg); errSave != nil {
			t.Fatal(errSave)
		}
		loaded, errReload := LoadConfig(path)
		if errReload != nil {
			t.Fatal(errReload)
		}
		if loaded.Codex.FingerprintModeValue() != mode || !loaded.Codex.IdentityConfuse {
			t.Fatalf("lost mode/sibling setting: %+v", loaded.Codex)
		}
		body, errJSON := json.Marshal(loaded)
		if errJSON != nil {
			t.Fatal(errJSON)
		}
		var response struct {
			Codex struct {
				FingerprintMode string `json:"fingerprint-mode"`
			} `json:"codex"`
		}
		if errDecode := json.Unmarshal(body, &response); errDecode != nil || response.Codex.FingerprintMode != mode {
			t.Fatalf("JSON API lost fingerprint mode: %v", errDecode)
		}
	}
	data, errRead := os.ReadFile(path)
	if errRead != nil || !strings.Contains(string(data), "# preserved") {
		t.Fatalf("comment not preserved: %v", errRead)
	}
}
