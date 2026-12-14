package management

import (
	"fmt"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/watcher/synthesizer"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
)

type configCredentialStatus struct {
	ID            string `json:"id"`
	Disabled      bool   `json:"disabled"`
	StatusMessage string `json:"status-message,omitempty"`
}

type geminiKeyWithAuthIndex struct {
	config.GeminiKey
	AuthIndex        string                  `json:"auth-index,omitempty"`
	CredentialStatus *configCredentialStatus `json:"credential-status,omitempty"`
}

type claudeKeyWithAuthIndex struct {
	config.ClaudeKey
	AuthIndex        string                  `json:"auth-index,omitempty"`
	CredentialStatus *configCredentialStatus `json:"credential-status,omitempty"`
}

type codexKeyWithAuthIndex struct {
	config.CodexKey
	AuthIndex        string                  `json:"auth-index,omitempty"`
	CredentialStatus *configCredentialStatus `json:"credential-status,omitempty"`
}

type xaiKeyWithAuthIndex struct {
	config.XAIKey
	AuthIndex        string                  `json:"auth-index,omitempty"`
	CredentialStatus *configCredentialStatus `json:"credential-status,omitempty"`
}

type metaKeyWithAuthIndex struct {
	config.MetaKey
	AuthIndex        string                  `json:"auth-index,omitempty"`
	CredentialStatus *configCredentialStatus `json:"credential-status,omitempty"`
}

type vertexCompatKeyWithAuthIndex struct {
	config.VertexCompatKey
	AuthIndex        string                  `json:"auth-index,omitempty"`
	CredentialStatus *configCredentialStatus `json:"credential-status,omitempty"`
}

type openAICompatibilityAPIKeyWithAuthIndex struct {
	config.OpenAICompatibilityAPIKey
	AuthIndex        string                  `json:"auth-index,omitempty"`
	CredentialStatus *configCredentialStatus `json:"credential-status,omitempty"`
}

type openAICompatibilityWithAuthIndex struct {
	CredentialStatus *configCredentialStatus       `json:"credential-status,omitempty"`
	ErrorPolicy      *config.CredentialErrorPolicy `json:"error-policy,omitempty"`
	TurnGuard        *config.TurnGuardConfig       `json:"turn-guard,omitempty"`
	config.RequestLimits
	Name                  string                                   `json:"name"`
	Priority              int                                      `json:"priority,omitempty"`
	Disabled              bool                                     `json:"disabled"`
	Prefix                string                                   `json:"prefix,omitempty"`
	BaseURL               string                                   `json:"base-url"`
	APIKeyEntries         []openAICompatibilityAPIKeyWithAuthIndex `json:"api-key-entries,omitempty"`
	Models                []config.OpenAICompatibilityModel        `json:"models,omitempty"`
	Headers               map[string]string                        `json:"headers,omitempty"`
	SupportPromptCacheKey bool                                     `json:"support-prompt-cache-key,omitempty"`
	NIMCompat             bool                                     `json:"nim-compat,omitempty"`
	DisableCooling        *bool                                    `json:"disable-cooling,omitempty"`
	RequestRetry          *int                                     `json:"request-retry,omitempty"`
	RequestScopedErrors   []config.RequestScopedErrorRule          `json:"request-scoped-errors,omitempty"`
	AuthIndex             string                                   `json:"auth-index,omitempty"`
}

func (h *Handler) liveAuthIndexByID() map[string]string {
	out := map[string]string{}
	if h == nil {
		return out
	}
	h.mu.Lock()
	manager := h.authManager
	h.mu.Unlock()
	if manager == nil {
		return out
	}
	// authManager.List() returns clones, so EnsureIndex only affects these copies.
	for _, auth := range manager.List() {
		if auth == nil {
			continue
		}
		id := strings.TrimSpace(auth.ID)
		if id == "" {
			continue
		}
		idx := strings.TrimSpace(auth.Index)
		if idx == "" {
			idx = auth.EnsureIndex()
		}
		if idx == "" {
			continue
		}
		out[id] = idx
	}
	return out
}

func (h *Handler) liveCredentialStatusByIndex() map[string]*configCredentialStatus {
	out := make(map[string]*configCredentialStatus)
	if h == nil || h.authManager == nil {
		return out
	}
	for _, auth := range h.authManager.List() {
		if auth == nil || isTenantRuntimeAuth(auth) {
			continue
		}
		out[auth.EnsureIndex()] = &configCredentialStatus{
			ID:            auth.ID,
			Disabled:      auth.Disabled || auth.Status == coreauth.StatusDisabled,
			StatusMessage: auth.StatusMessage,
		}
	}
	return out
}

type apiKeyConfigIdentity interface {
	GetAPIKey() string
	GetBaseURL() string
	GetProxyURL() string
	GetPrefix() string
	GetHeaders() map[string]string
}

func apiKeyConfigAuthIndices[T apiKeyConfigIdentity](entries []T, kind string, liveIndexByID map[string]string) []string {
	indices := make([]string, len(entries))
	idGen := synthesizer.NewStableIDGenerator()
	legacyIDGen := synthesizer.NewStableIDGenerator()
	provider := strings.TrimSuffix(kind, ":apikey")
	for i := range entries {
		key := strings.TrimSpace(entries[i].GetAPIKey())
		base := strings.TrimSpace(entries[i].GetBaseURL())
		if key == "" && base == "" {
			continue
		}
		id, _ := idGen.Next(kind, key, base, strings.TrimSpace(entries[i].GetProxyURL()), strings.TrimSpace(entries[i].GetPrefix()), config.FormatSortedHeaders(entries[i].GetHeaders()))
		if key != "" {
			legacyID, _ := legacyIDGen.Next(kind, key, base)
			if liveIndexByID[id] == "" && liveIndexByID[legacyID] != "" {
				id = legacyID
			}
		}
		indices[i] = configAuthIndex(liveIndexByID, &coreauth.Auth{
			ID:       id,
			Provider: provider,
			Attributes: map[string]string{
				"api_key":  key,
				"base_url": strings.TrimSpace(entries[i].GetBaseURL()),
			},
		})
	}
	return indices
}

func vertexConfigAuthIndices(entries []config.VertexCompatKey, liveIndexByID map[string]string) []string {
	indices := make([]string, len(entries))
	idGen := synthesizer.NewStableIDGenerator()
	for i := range entries {
		entry := entries[i]
		id, _ := idGen.Next("vertex:apikey", entry.APIKey, entry.BaseURL, entry.ProxyURL)
		indices[i] = configAuthIndex(liveIndexByID, &coreauth.Auth{
			ID:       id,
			Provider: "vertex",
			Attributes: map[string]string{
				"api_key":  strings.TrimSpace(entry.APIKey),
				"base_url": strings.TrimSpace(entry.BaseURL),
			},
		})
	}
	return indices
}

func configAuthIndex(liveIndexByID map[string]string, auth *coreauth.Auth) string {
	if auth == nil {
		return ""
	}
	if authIndex := strings.TrimSpace(liveIndexByID[auth.ID]); authIndex != "" {
		return authIndex
	}
	return strings.TrimSpace(auth.EnsureIndex())
}

type openAICompatibilityAuthIndexSet struct {
	AuthIndex     string
	APIKeyIndices []string
}

func openAICompatibilityAuthIndexSets(entries []config.OpenAICompatibility, liveIndexByID map[string]string) []openAICompatibilityAuthIndexSet {
	normalized := normalizedOpenAICompatibilityEntries(entries)
	sets := make([]openAICompatibilityAuthIndexSet, len(normalized))
	idGen := synthesizer.NewStableIDGenerator()
	for i := range normalized {
		entry := normalized[i]
		providerName := strings.ToLower(strings.TrimSpace(entry.Name))
		if providerName == "" {
			providerName = "openai-compatibility"
		}
		idKind := fmt.Sprintf("openai-compatibility:%s", providerName)
		if len(entry.APIKeyEntries) == 0 {
			id, _ := idGen.Next(idKind, entry.BaseURL)
			sets[i].AuthIndex = configAuthIndex(liveIndexByID, &coreauth.Auth{
				ID:       id,
				Provider: "openai-compatibility",
				Attributes: map[string]string{
					"base_url":    strings.TrimSpace(entry.BaseURL),
					"compat_name": entry.Name,
				},
			})
			continue
		}
		sets[i].APIKeyIndices = make([]string, len(entry.APIKeyEntries))
		for j := range entry.APIKeyEntries {
			apiKeyEntry := entry.APIKeyEntries[j]
			id, _ := idGen.Next(idKind, apiKeyEntry.APIKey, entry.BaseURL, apiKeyEntry.ProxyURL)
			sets[i].APIKeyIndices[j] = configAuthIndex(liveIndexByID, &coreauth.Auth{
				ID:       id,
				Provider: "openai-compatibility",
				Attributes: map[string]string{
					"api_key":     strings.TrimSpace(apiKeyEntry.APIKey),
					"base_url":    strings.TrimSpace(entry.BaseURL),
					"compat_name": entry.Name,
				},
			})
		}
	}
	return sets
}

func (s openAICompatibilityAuthIndexSet) all() []string {
	out := make([]string, 0, len(s.APIKeyIndices)+1)
	if s.AuthIndex != "" {
		out = append(out, s.AuthIndex)
	}
	for _, authIndex := range s.APIKeyIndices {
		if authIndex != "" {
			out = append(out, authIndex)
		}
	}
	return out
}

func allOpenAICompatibilityAuthIndices(entries []config.OpenAICompatibility, liveIndexByID map[string]string) []string {
	sets := openAICompatibilityAuthIndexSets(entries, liveIndexByID)
	out := make([]string, 0, len(sets))
	for i := range sets {
		out = append(out, sets[i].all()...)
	}
	return out
}

// deletedAuthIndices returns live auth indices present in oldIndices but absent
// from newIndices so client-group bindings can be dropped with a full replace.
func deletedAuthIndices(oldIndices, newIndices []string) []string {
	keep := make(map[string]struct{}, len(newIndices))
	for _, idx := range newIndices {
		idx = strings.TrimSpace(idx)
		if idx == "" {
			continue
		}
		keep[idx] = struct{}{}
	}
	out := make([]string, 0)
	seen := make(map[string]struct{})
	for _, idx := range oldIndices {
		idx = strings.TrimSpace(idx)
		if idx == "" {
			continue
		}
		if _, ok := keep[idx]; ok {
			continue
		}
		if _, dup := seen[idx]; dup {
			continue
		}
		seen[idx] = struct{}{}
		out = append(out, idx)
	}
	return out
}

func findAPIKeyConfigIndexByAuthIndex[T apiKeyConfigIdentity](entries []T, kind string, target string, liveIndexByID map[string]string) int {
	target = strings.TrimSpace(target)
	if target == "" || len(entries) == 0 || len(liveIndexByID) == 0 {
		return -1
	}
	indices := apiKeyConfigAuthIndices(entries, kind, liveIndexByID)
	for i, authIndex := range indices {
		if authIndex == target {
			return i
		}
	}
	return -1
}

func findVertexConfigIndexByAuthIndex(entries []config.VertexCompatKey, target string, liveIndexByID map[string]string) int {
	target = strings.TrimSpace(target)
	if target == "" || len(entries) == 0 || len(liveIndexByID) == 0 {
		return -1
	}
	idGen := synthesizer.NewStableIDGenerator()
	for i := range entries {
		entry := entries[i]
		id, _ := idGen.Next("vertex:apikey", entry.APIKey, entry.BaseURL, entry.ProxyURL)
		if strings.TrimSpace(liveIndexByID[id]) == target {
			return i
		}
	}
	return -1
}

func (h *Handler) geminiKeysWithAuthIndex() []geminiKeyWithAuthIndex {
	liveStatuses := h.liveCredentialStatusByIndex()
	if h == nil {
		return nil
	}
	liveIndexByID := h.liveAuthIndexByID()

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cfg == nil {
		return nil
	}

	authIndices := apiKeyConfigAuthIndices(h.cfg.GeminiKey, "gemini:apikey", liveIndexByID)
	out := make([]geminiKeyWithAuthIndex, len(h.cfg.GeminiKey))
	for i := range h.cfg.GeminiKey {
		entry := h.cfg.GeminiKey[i]
		out[i] = geminiKeyWithAuthIndex{
			GeminiKey:        entry,
			AuthIndex:        authIndices[i],
			CredentialStatus: liveStatuses[authIndices[i]],
		}
	}
	return out
}

func (h *Handler) interactionsKeysWithAuthIndex() []geminiKeyWithAuthIndex {
	liveStatuses := h.liveCredentialStatusByIndex()
	if h == nil {
		return nil
	}
	liveIndexByID := h.liveAuthIndexByID()

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cfg == nil {
		return nil
	}

	authIndices := apiKeyConfigAuthIndices(h.cfg.InteractionsKey, "gemini-interactions:apikey", liveIndexByID)
	out := make([]geminiKeyWithAuthIndex, len(h.cfg.InteractionsKey))
	for i := range h.cfg.InteractionsKey {
		entry := h.cfg.InteractionsKey[i]
		out[i] = geminiKeyWithAuthIndex{
			GeminiKey:        entry,
			AuthIndex:        authIndices[i],
			CredentialStatus: liveStatuses[authIndices[i]],
		}
	}
	return out
}

func (h *Handler) claudeKeysWithAuthIndex() []claudeKeyWithAuthIndex {
	liveStatuses := h.liveCredentialStatusByIndex()
	if h == nil {
		return nil
	}
	liveIndexByID := h.liveAuthIndexByID()

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cfg == nil {
		return nil
	}

	authIndices := apiKeyConfigAuthIndices(h.cfg.ClaudeKey, "claude:apikey", liveIndexByID)
	out := make([]claudeKeyWithAuthIndex, len(h.cfg.ClaudeKey))
	for i := range h.cfg.ClaudeKey {
		entry := h.cfg.ClaudeKey[i]
		out[i] = claudeKeyWithAuthIndex{
			ClaudeKey:        entry,
			AuthIndex:        authIndices[i],
			CredentialStatus: liveStatuses[authIndices[i]],
		}
	}
	return out
}

func (h *Handler) codexKeysWithAuthIndex() []codexKeyWithAuthIndex {
	liveStatuses := h.liveCredentialStatusByIndex()
	if h == nil {
		return nil
	}
	liveIndexByID := h.liveAuthIndexByID()

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cfg == nil {
		return nil
	}

	authIndices := apiKeyConfigAuthIndices(h.cfg.CodexKey, "codex:apikey", liveIndexByID)
	out := make([]codexKeyWithAuthIndex, len(h.cfg.CodexKey))
	for i := range h.cfg.CodexKey {
		entry := h.cfg.CodexKey[i]
		out[i] = codexKeyWithAuthIndex{
			CodexKey:         entry,
			AuthIndex:        authIndices[i],
			CredentialStatus: liveStatuses[authIndices[i]],
		}
	}
	return out
}

func (h *Handler) xaiKeysWithAuthIndex() []xaiKeyWithAuthIndex {
	liveStatuses := h.liveCredentialStatusByIndex()
	if h == nil {
		return nil
	}
	liveIndexByID := h.liveAuthIndexByID()

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cfg == nil {
		return nil
	}

	authIndices := apiKeyConfigAuthIndices(h.cfg.XAIKey, "xai:apikey", liveIndexByID)
	out := make([]xaiKeyWithAuthIndex, len(h.cfg.XAIKey))
	for i := range h.cfg.XAIKey {
		entry := h.cfg.XAIKey[i]
		out[i] = xaiKeyWithAuthIndex{
			XAIKey:           entry,
			AuthIndex:        authIndices[i],
			CredentialStatus: liveStatuses[authIndices[i]],
		}
	}
	return out
}

func (h *Handler) metaKeysWithAuthIndex() []metaKeyWithAuthIndex {
	liveStatuses := h.liveCredentialStatusByIndex()
	if h == nil {
		return nil
	}
	liveIndexByID := h.liveAuthIndexByID()

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cfg == nil {
		return nil
	}

	idGen := synthesizer.NewStableIDGenerator()
	out := make([]metaKeyWithAuthIndex, len(h.cfg.MetaKey))
	for i := range h.cfg.MetaKey {
		entry := h.cfg.MetaKey[i]
		authIndex := ""
		key := strings.TrimSpace(entry.APIKey)
		base := strings.TrimSpace(entry.BaseURL)
		proxyURL := strings.TrimSpace(entry.ProxyURL)
		prefix := strings.TrimSpace(entry.Prefix)
		if key != "" || base != "" {
			id, _ := idGen.Next("meta:apikey", key, base, proxyURL, prefix, config.FormatSortedHeaders(entry.Headers))
			authIndex = liveIndexByID[id]
		}
		out[i] = metaKeyWithAuthIndex{
			MetaKey:          entry,
			AuthIndex:        authIndex,
			CredentialStatus: liveStatuses[authIndex],
		}
	}
	return out
}

func (h *Handler) vertexCompatKeysWithAuthIndex() []vertexCompatKeyWithAuthIndex {
	liveStatuses := h.liveCredentialStatusByIndex()
	if h == nil {
		return nil
	}
	liveIndexByID := h.liveAuthIndexByID()

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cfg == nil {
		return nil
	}

	authIndices := vertexConfigAuthIndices(h.cfg.VertexCompatAPIKey, liveIndexByID)
	out := make([]vertexCompatKeyWithAuthIndex, len(h.cfg.VertexCompatAPIKey))
	for i := range h.cfg.VertexCompatAPIKey {
		entry := h.cfg.VertexCompatAPIKey[i]
		out[i] = vertexCompatKeyWithAuthIndex{
			VertexCompatKey:  entry,
			AuthIndex:        authIndices[i],
			CredentialStatus: liveStatuses[authIndices[i]],
		}
	}
	return out
}

func (h *Handler) openAICompatibilityWithAuthIndex() []openAICompatibilityWithAuthIndex {
	liveStatuses := h.liveCredentialStatusByIndex()
	if h == nil {
		return nil
	}
	liveIndexByID := h.liveAuthIndexByID()

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cfg == nil {
		return nil
	}

	normalized := normalizedOpenAICompatibilityEntries(h.cfg.OpenAICompatibility)
	authIndexSets := openAICompatibilityAuthIndexSets(normalized, liveIndexByID)
	out := make([]openAICompatibilityWithAuthIndex, len(normalized))
	for i := range normalized {
		entry := normalized[i]

		response := openAICompatibilityWithAuthIndex{
			RequestLimits:         entry.RequestLimits,
			TurnGuard:             entry.TurnGuard,
			Name:                  entry.Name,
			Priority:              entry.Priority,
			Disabled:              entry.Disabled,
			Prefix:                entry.Prefix,
			BaseURL:               entry.BaseURL,
			Models:                entry.Models,
			Headers:               entry.Headers,
			SupportPromptCacheKey: entry.SupportPromptCacheKey,
			NIMCompat:             entry.NIMCompat,
			DisableCooling:        entry.DisableCooling,
			ErrorPolicy:           entry.ErrorPolicy,
			RequestRetry:          entry.RequestRetry,
			RequestScopedErrors:   entry.RequestScopedErrors,
			AuthIndex:             authIndexSets[i].AuthIndex,
			CredentialStatus:      liveStatuses[authIndexSets[i].AuthIndex],
		}
		if len(entry.APIKeyEntries) > 0 {
			response.APIKeyEntries = make([]openAICompatibilityAPIKeyWithAuthIndex, len(entry.APIKeyEntries))
			for j := range entry.APIKeyEntries {
				apiKeyEntry := entry.APIKeyEntries[j]
				response.APIKeyEntries[j] = openAICompatibilityAPIKeyWithAuthIndex{
					OpenAICompatibilityAPIKey: apiKeyEntry,
					AuthIndex:                 authIndexSets[i].APIKeyIndices[j],
					CredentialStatus:          liveStatuses[authIndexSets[i].APIKeyIndices[j]],
				}
			}
		}
		out[i] = response
	}
	return out
}
