package auth

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	internalconfig "github.com/router-for-me/CLIProxyAPI/v7/internal/config"
)

// Request-scoped error actions.
const (
	RequestScopedActionStop                = "stop"
	RequestScopedActionStopAndCooldown     = "stop-and-cooldown"
	RequestScopedActionContinue            = "continue"
	RequestScopedActionContinueAndCooldown = "continue-and-cooldown"
)

type requestStopError struct {
	error
}

func (e requestStopError) Unwrap() error {
	return e.error
}

func (e requestStopError) IsRequestStop() bool {
	return true
}

func isRequestStopError(err error) bool {
	if err == nil {
		return false
	}
	type stopChecker interface {
		IsRequestStop() bool
	}
	var sc stopChecker
	return errors.As(err, &sc) && sc != nil && sc.IsRequestStop()
}

func unwrapRequestStopError(err error) error {
	var stopErr requestStopError
	if errors.As(err, &stopErr) {
		return stopErr.error
	}
	return err
}

func wrapRequestStopError(err error) error {
	if err == nil {
		return nil
	}
	return requestStopError{error: unwrapRequestStopError(err)}
}

func (m *Manager) runtimeConfigSnapshot() *internalconfig.Config {
	if m == nil {
		return nil
	}
	cfg, _ := m.runtimeConfig.Load().(*internalconfig.Config)
	return cfg
}

// extractRequestScopedErrorRules retrieves the configured RequestScopedErrorRule list for an auth.
func extractRequestScopedErrorRules(auth *Auth, cfg *internalconfig.Config) []internalconfig.RequestScopedErrorRule {
	if auth != nil {
		// A selected auth may predate a hot reload. Prefer the current Codex
		// entry (including removal of a rule) only for the same endpoint and key.
		if cfg != nil && !cfg.Home.Enabled && auth.AuthSourceKind() == AuthSourceConfig && strings.EqualFold(auth.Provider, "codex") {
			if entry := resolveCodexAPIKeyConfig(cfg, auth); entry != nil &&
				strings.TrimSpace(entry.APIKey) == strings.TrimSpace(auth.Attributes[AttributeAPIKey]) &&
				strings.TrimSpace(entry.BaseURL) == strings.TrimSpace(auth.Attributes["base_url"]) {
				return entry.RequestScopedErrors
			}
		}
		meta := auth.SnapshotMetadata()
		raw, ok := meta["request_scoped_errors"]
		if !ok {
			raw, ok = meta["request-scoped-errors"]
		}
		if ok && raw != nil {
			switch typed := raw.(type) {
			case []internalconfig.RequestScopedErrorRule:
				if len(typed) > 0 {
					return typed
				}
			case []any:
				var rules []internalconfig.RequestScopedErrorRule
				if data, errMarshal := json.Marshal(typed); errMarshal == nil {
					if errUnmarshal := json.Unmarshal(data, &rules); errUnmarshal == nil && len(rules) > 0 {
						return rules
					}
				}
			}
		}
	}
	if cfg == nil || auth == nil {
		return nil
	}

	if auth.AuthKind() == AuthKindOAuth {
		if len(cfg.OAuthRequestScopedErrors) > 0 {
			provider := strings.ToLower(strings.TrimSpace(auth.Provider))
			if rules, ok := cfg.OAuthRequestScopedErrors[provider]; ok && len(rules) > 0 {
				return rules
			}
		}
		return nil
	}

	provider := strings.ToLower(strings.TrimSpace(auth.Provider))
	index := -1
	if auth.Attributes != nil {
		if idxStr, ok := auth.Attributes[AttributeConfigIndex]; ok {
			if parsed, errIndex := strconv.Atoi(strings.TrimSpace(idxStr)); errIndex == nil && parsed >= 0 {
				index = parsed
			}
		}
	}

	providerKey := ""
	compatName := ""
	if auth.Attributes != nil {
		providerKey = auth.Attributes["provider_key"]
		compatName = auth.Attributes["compat_name"]
	}
	if compatName == "" {
		if strings.HasPrefix(provider, "openai-compatible-") {
			compatName = strings.TrimPrefix(provider, "openai-compatible-")
		} else if strings.HasPrefix(provider, "openai-compatibility:") {
			compatName = strings.TrimPrefix(provider, "openai-compatibility:")
		}
	}
	if compatName != "" || providerKey != "" || provider == "openai-compatibility" || strings.HasPrefix(provider, "openai-compatibility:") || strings.HasPrefix(provider, "openai-compatible") {
		if entry := resolveOpenAICompatConfigForAuth(cfg, auth, providerKey, compatName); entry != nil {
			return entry.RequestScopedErrors
		}
	}

	switch provider {
	case "vertex":
		if index >= 0 && index < len(cfg.VertexCompatAPIKey) {
			return cfg.VertexCompatAPIKey[index].RequestScopedErrors
		}
	case "claude":
		if index >= 0 && index < len(cfg.ClaudeKey) {
			return cfg.ClaudeKey[index].RequestScopedErrors
		}
	case "codex":
		if index >= 0 && index < len(cfg.CodexKey) {
			return cfg.CodexKey[index].RequestScopedErrors
		}
	case "xai":
		if index >= 0 && index < len(cfg.XAIKey) {
			return cfg.XAIKey[index].RequestScopedErrors
		}
	case "meta":
		if index >= 0 && index < len(cfg.MetaKey) {
			return cfg.MetaKey[index].RequestScopedErrors
		}
	case "gemini":
		if index >= 0 && index < len(cfg.GeminiKey) {
			return cfg.GeminiKey[index].RequestScopedErrors
		}
	case "decisions-openai", "decisions-typesafe", "decisions-gemini":
		if entry := ResolveDecisionsAPIKeyConfig(cfg, auth); entry != nil {
			return entry.RequestScopedErrors
		}
	case "interactions", "gemini-interactions":
		if index >= 0 && index < len(cfg.InteractionsKey) {
			return cfg.InteractionsKey[index].RequestScopedErrors
		}
	}

	return nil
}

func extractErrorBody(err error) string {
	if err == nil {
		return ""
	}
	type responseBodyProvider interface {
		ResponseBody() []byte
	}
	var rbp responseBodyProvider
	if errors.As(err, &rbp) && rbp != nil {
		if b := rbp.ResponseBody(); len(b) > 0 {
			return string(b)
		}
	}
	var authErr *Error
	if errors.As(err, &authErr) && authErr != nil && authErr.Message != "" {
		return authErr.Message
	}
	return err.Error()
}

// matchRequestScopedErrorAction evaluates an error against the auth's RequestScopedErrors rules.
// If a rule matches, it returns (action, true).
// If no rule matches, it returns ("", false).
func matchRequestScopedErrorAction(auth *Auth, err error, cfg *internalconfig.Config) (string, bool) {
	rule, ok := matchRequestScopedErrorRule(auth, err, cfg)
	return rule.Action, ok
}

// StreamRetryMatcher lets a provider hold a safe handshake only when the
// credential has explicit retries. The manager owns the budget and replay.
func (a *Auth) StreamRetryMatcher(cfg *internalconfig.Config) func(error) bool {
	rules := extractRequestScopedErrorRules(a, cfg)
	for _, rule := range rules {
		if rule.RetryCount > 0 && rule.Status > 0 {
			return func(err error) bool {
				matched, ok := matchRequestScopedRule(rules, err)
				return ok && matched.RetryCount > 0
			}
		}
	}
	return nil
}

func matchRequestScopedErrorRule(auth *Auth, err error, cfg *internalconfig.Config) (internalconfig.RequestScopedErrorRule, bool) {
	return matchRequestScopedRule(extractRequestScopedErrorRules(auth, cfg), err)
}

func matchRequestScopedRule(rules []internalconfig.RequestScopedErrorRule, err error) (internalconfig.RequestScopedErrorRule, bool) {
	if err == nil || len(rules) == 0 {
		return internalconfig.RequestScopedErrorRule{}, false
	}

	statusCode := statusCodeFromError(err)
	body := extractErrorBody(err)

	for _, rule := range rules {
		if rule.Status <= 0 || rule.Status != statusCode {
			continue
		}
		// Empty body filters make this a status-only rule. Nonempty text and
		// regex filters retain their existing OR matching semantics.
		hasBodyFilter := false
		matched := false
		for _, substr := range rule.Match {
			if strings.TrimSpace(substr) == "" {
				continue
			}
			hasBodyFilter = true
			if strings.Contains(body, substr) {
				matched = true
				break
			}
		}
		if !matched {
			for _, pattern := range rule.MatchRegexr {
				if strings.TrimSpace(pattern) == "" {
					continue
				}
				hasBodyFilter = true
				if re, errCompile := regexp.Compile(pattern); errCompile == nil && re.MatchString(body) {
					matched = true
					break
				}
			}
		}
		if hasBodyFilter && !matched {
			continue
		}

		action := strings.ToLower(strings.TrimSpace(rule.Action))
		switch action {
		case RequestScopedActionStop,
			RequestScopedActionStopAndCooldown,
			RequestScopedActionContinue,
			RequestScopedActionContinueAndCooldown:
			rule.Action = action
			return rule, true
		default:
			continue
		}
	}

	return internalconfig.RequestScopedErrorRule{}, false
}

func applyRequestScopedActionToResult(action string, okAction bool, result *Result) {
	if !okAction || result == nil || result.Error == nil {
		return
	}
	if action == RequestScopedActionStop || action == RequestScopedActionContinue {
		result.Error.Code = ErrorCodeRequestScoped
	} else if action == RequestScopedActionStopAndCooldown || action == RequestScopedActionContinueAndCooldown {
		result.Error.Code = ErrorCodeForceCooldown
	}
}

func isRequestScopedStop(action string, okAction bool) bool {
	return okAction && (action == RequestScopedActionStop || action == RequestScopedActionStopAndCooldown)
}
