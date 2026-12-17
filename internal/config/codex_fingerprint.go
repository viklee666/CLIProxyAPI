package config

import "strings"

const (
	CodexFingerprintOff     = "off"
	CodexFingerprintDevice  = "device"
	CodexFingerprintSession = "session"
	CodexFingerprintFull    = "full"
)

// FingerprintModeValue keeps convergence opt-in, including for unknown configuration values.
func (c CodexConfig) FingerprintModeValue() string {
	switch mode := strings.ToLower(strings.TrimSpace(c.FingerprintMode)); mode {
	case CodexFingerprintDevice, CodexFingerprintSession, CodexFingerprintFull:
		return mode
	default:
		return CodexFingerprintOff
	}
}
