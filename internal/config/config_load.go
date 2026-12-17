package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"

	log "github.com/sirupsen/logrus"
	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
)

// LoadConfig loads the configuration and applies startup file rewrites.
func LoadConfig(configFile string) (*Config, error) {
	return LoadConfigOptional(configFile, false)
}

// ComputeSourceHash returns the lowercase hex SHA-256 of the exact file bytes.
func ComputeSourceHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// PrepareConfigFileForUpload applies startup rewrites and verifies that no
// plaintext management secret would be uploaded. Prefer the variant returning
// the verified bytes to avoid racing another write.
func PrepareConfigFileForUpload(configFile string) error {
	_, err := PrepareConfigFileForUploadWithOptional(configFile, false)
	return err
}

// PrepareConfigFileForUploadWithOptional returns the verified bytes from the
// same locked transaction that performed startup rewrites. Upload these bytes
// directly, not a later read. A nil slice with no error means optional standby
// and must not be uploaded. A required rewrite on a read-only file is an error.
func PrepareConfigFileForUploadWithOptional(configFile string, optional bool) ([]byte, error) {
	_, snapshot, err := loadConfigFile(configFile, optional, true)
	return snapshot, err
}

// LoadConfigOptional loads the config or returns the optional standby defaults
// for missing files, directories, empty input and YAML decoding failures. A
// valid read-only config can use a process-local generated server identity.
func LoadConfigOptional(configFile string, optional bool) (*Config, error) {
	cfg, _, err := loadConfigFile(configFile, optional, false)
	return cfg, err
}

func loadConfigFile(configFile string, optional, forUpload bool) (cfg *Config, snapshot []byte, err error) {
	err = withConfigFile(configFile, configWriteIfPossible, func(file *lockedConfigFile) error {
		data := file.snapshot.data
		parsed, errParse := validateStartupConfig(data, optional)
		if errParse != nil {
			return errParse
		}
		cfg = parsed.cfg
		if len(parsed.docs) == 0 {
			return nil
		}
		generated := cfg.ServerID == ""
		if generated {
			cfg.ServerID = lookupEphemeralServerID(file.snapshot.info)
			if cfg.ServerID == "" {
				cfg.ServerID, errParse = newServerID()
				if errParse != nil {
					return errParse
				}
			}
		}
		prepared, errPrepare := prepareStartupConfig(data, parsed, forUpload)
		if errPrepare != nil {
			return errPrepare
		}
		committed, errWrite := file.replace(prepared)
		if errWrite != nil {
			if forUpload || file.writeError == nil || !isConfigReadOnly(errWrite) {
				return fmt.Errorf("persist startup config: %w", errWrite)
			}
			if generated && lookupEphemeralServerID(file.snapshot.info) == "" {
				rememberEphemeralServerID(file.snapshot.info, cfg.ServerID)
			}
			log.Debug("configuration is read-only; startup rewrites were not persisted")
			committed = file.snapshot
		}
		if !generated {
			forgetEphemeralServerID(file.snapshot.info)
		}
		if !forUpload {
			cfg.sanitizeStartupConfig()
		}
		cfg.SourceHash = committed.SourceHash()
		snapshot = committed.data
		return nil
	})
	if err != nil {
		if optional && !errors.Is(err, ErrConfigFileChanged) && (errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrConfigFileDirectory)) {
			return standbyConfig(), nil, nil
		}
		return nil, nil, err
	}

	cfg.RemoteManagement.PanelGitHubRepository = strings.TrimSpace(cfg.RemoteManagement.PanelGitHubRepository)
	if cfg.RemoteManagement.PanelGitHubRepository == "" {
		cfg.RemoteManagement.PanelGitHubRepository = DefaultPanelGitHubRepository
	}

	cfg.Pprof.Addr = strings.TrimSpace(cfg.Pprof.Addr)
	if cfg.Pprof.Addr == "" {
		cfg.Pprof.Addr = DefaultPprofAddr
	}

	if cfg.LogsMaxTotalSizeMB < 0 {
		cfg.LogsMaxTotalSizeMB = 0
	}

	if cfg.ErrorLogsMaxFiles < 0 {
		cfg.ErrorLogsMaxFiles = 10
	}

	if cfg.RedisUsageQueueRetentionSeconds <= 0 {
		cfg.RedisUsageQueueRetentionSeconds = 60
	} else if cfg.RedisUsageQueueRetentionSeconds > 3600 {
		log.WithField("value", cfg.RedisUsageQueueRetentionSeconds).Warn("redis-usage-queue-retention-seconds too large; clamping to 3600")
		cfg.RedisUsageQueueRetentionSeconds = 3600
	}

	if cfg.MaxRetryCredentials < 0 {
		cfg.MaxRetryCredentials = 0
	}

	cfg.NormalizePluginsConfig()
	if errResolvePluginsDir := cfg.ResolvePluginsDir(); errResolvePluginsDir != nil && cfg.Plugins.Enabled {
		return nil, errResolvePluginsDir
	}

	// Sanitize Gemini API key configuration and migrate legacy entries.
	cfg.SanitizeGeminiKeys()

	// Sanitize native Interactions API key configuration.
	cfg.SanitizeInteractionsKeys()
	if errDecisions := cfg.NormalizeDecisionsKeys(); errDecisions != nil {
		return nil, errDecisions
	}

	// Sanitize Vertex-compatible API keys.
	cfg.SanitizeVertexCompatKeys()

	// Sanitize Codex keys: drop entries without base-url
	cfg.SanitizeCodexKeys()

	// Sanitize xAI keys: drop entries without base-url
	cfg.SanitizeXAIKeys()

	// Sanitize Meta keys.
	cfg.SanitizeMetaKeys()

	// Sanitize Codex header defaults.
	cfg.SanitizeCodexHeaderDefaults()

	// Sanitize Claude header defaults.
	cfg.SanitizeClaudeHeaderDefaults()

	// Sanitize Claude key headers
	cfg.SanitizeClaudeKeys()

	// Sanitize OpenAI compatibility providers: drop entries without base-url
	cfg.SanitizeOpenAICompatibility()

	// Normalize OAuth provider model exclusion map.
	cfg.OAuthExcludedModels = NormalizeOAuthExcludedModels(cfg.OAuthExcludedModels)

	// Normalize global OAuth model name aliases.
	cfg.SanitizeOAuthModelAlias()

	// Normalize global OAuth request-scoped error rules.
	cfg.SanitizeOAuthRequestScopedErrors()

	// Validate raw payload rules and drop invalid entries.
	cfg.SanitizePayloadRules()

	// Return the populated configuration struct.
	return &cfg, nil
}
