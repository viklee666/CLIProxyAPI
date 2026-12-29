package management

import (
	"strconv"
	"strings"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/watcher/synthesizer"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	log "github.com/sirupsen/logrus"
	"gopkg.in/yaml.v3"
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

func liveAuthIndexFromManager(manager *coreauth.Manager) map[string]string {
	out := map[string]string{}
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
	cfg := &config.Config{}
	switch typed := any(entries).(type) {
	case []config.GeminiKey:
		if kind == "gemini-interactions:apikey" {
			cfg.InteractionsKey = typed
		} else {
			cfg.GeminiKey = typed
		}
	case []config.ClaudeKey:
		cfg.ClaudeKey = typed
	case []config.CodexKey:
		switch kind {
		case "xai:apikey":
			cfg.XAIKey = typed
		case "meta:apikey":
			cfg.MetaKey = typed
		default:
			cfg.CodexKey = typed
		}
	case []config.DecisionsKey:
		cfg.DecisionsKey = typed
	}
	return synthesizedConfigAuthIndices(cfg, len(entries), liveIndexByID)
}

func vertexConfigAuthIndices(entries []config.VertexCompatKey, liveIndexByID map[string]string) []string {
	return synthesizedConfigAuthIndices(&config.Config{VertexCompatAPIKey: entries}, len(entries), liveIndexByID)
}

// Use the watcher identity builder so live lookup and unloaded credential bindings
// agree on proxy, prefix, headers and connection-pool identity.
func synthesizeConfigIdentityAuths(cfg *config.Config) []*coreauth.Auth {
	auths, err := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{
		Config:      cfg,
		IDGenerator: synthesizer.NewStableIDGenerator(),
	})
	if err != nil {
		log.WithError(err).Error("failed to derive management credential identities")
		return nil
	}
	return auths
}

func synthesizedConfigAuthIndices(cfg *config.Config, count int, liveIndexByID map[string]string) []string {
	indices := make([]string, count)
	for _, auth := range synthesizeConfigIdentityAuths(cfg) {
		index, err := strconv.Atoi(auth.Attributes["config_index"])
		if err == nil && index >= 0 && index < len(indices) {
			indices[index] = configAuthIndex(liveIndexByID, auth)
		}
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
	for i := range normalized {
		// Disabled records still need identities for group binding cleanup.
		normalized[i].Disabled = false
		sets[i].APIKeyIndices = make([]string, len(normalized[i].APIKeyEntries))
	}
	positions := make([]int, len(normalized))
	for _, auth := range synthesizeConfigIdentityAuths(&config.Config{OpenAICompatibility: normalized}) {
		index, err := strconv.Atoi(auth.Attributes["config_index"])
		if err != nil || index < 0 || index >= len(sets) {
			continue
		}
		if len(sets[index].APIKeyIndices) == 0 {
			sets[index].AuthIndex = configAuthIndex(liveIndexByID, auth)
		} else if positions[index] < len(sets[index].APIKeyIndices) {
			sets[index].APIKeyIndices[positions[index]] = configAuthIndex(liveIndexByID, auth)
			positions[index]++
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

func openAICompatibilityAuthIndexRenames(oldEntries, newEntries []config.OpenAICompatibility, liveIndexByID map[string]string) [][2]string {
	oldSets := openAICompatibilityAuthIndexSets(oldEntries, liveIndexByID)
	newSets := openAICompatibilityAuthIndexSets(newEntries, liveIndexByID)
	limit := len(oldSets)
	if len(newSets) < limit {
		limit = len(newSets)
	}
	renames := make([][2]string, 0)
	for i := 0; i < limit; i++ {
		renames = append(renames, authIndexRenames(oldSets[i].all(), newSets[i].all())...)
	}
	return renames
}

func allOpenAICompatibilityAuthIndices(entries []config.OpenAICompatibility, liveIndexByID map[string]string) []string {
	sets := openAICompatibilityAuthIndexSets(entries, liveIndexByID)
	out := make([]string, 0, len(sets))
	for i := range sets {
		out = append(out, sets[i].all()...)
	}
	return out
}

func allConfigAuthIndices(cfg *config.Config, liveIndexByID map[string]string) []string {
	if cfg == nil {
		return nil
	}
	copyConfig := *cfg
	copyConfig.OpenAICompatibility = normalizedOpenAICompatibilityEntries(cfg.OpenAICompatibility)
	for i := range copyConfig.OpenAICompatibility {
		copyConfig.OpenAICompatibility[i].Disabled = false
	}
	auths := synthesizeConfigIdentityAuths(&copyConfig)
	indices := make([]string, 0, len(auths))
	for _, auth := range auths {
		indices = append(indices, configAuthIndex(liveIndexByID, auth))
	}
	return indices
}

// authIndexRenames pairs records that occupy the same provider slot before and
// after an edit. It is used by full-list saves where the request does not carry
// a separate record-level patch target.
func authIndexRenames(oldIndices, newIndices []string) [][2]string {
	limit := len(oldIndices)
	if len(newIndices) < limit {
		limit = len(newIndices)
	}
	renames := make([][2]string, 0)
	newSet := make(map[string]struct{}, len(newIndices))
	oldSet := make(map[string]struct{}, len(oldIndices))
	for _, rawIndex := range newIndices {
		if index := strings.TrimSpace(rawIndex); index != "" {
			newSet[index] = struct{}{}
		}
	}
	for _, rawIndex := range oldIndices {
		if index := strings.TrimSpace(rawIndex); index != "" {
			oldSet[index] = struct{}{}
		}
	}
	for i := 0; i < limit; i++ {
		oldIndex := strings.TrimSpace(oldIndices[i])
		newIndex := strings.TrimSpace(newIndices[i])
		if oldIndex == "" || newIndex == "" || oldIndex == newIndex {
			continue
		}
		if _, stillPresent := newSet[oldIndex]; stillPresent {
			continue
		}
		if _, alreadyPresent := oldSet[newIndex]; alreadyPresent {
			continue
		}
		renames = append(renames, [2]string{oldIndex, newIndex})
	}
	return renames
}

// authIndexMigrations returns a move when the old auth index no longer exists,
// or a copy when another record still uses the old index.
func authIndexMigrations(oldIndex, newIndex string, currentIndices []string) (renames, copies [][2]string) {
	oldIndex = strings.TrimSpace(oldIndex)
	newIndex = strings.TrimSpace(newIndex)
	if oldIndex == "" || newIndex == "" || oldIndex == newIndex {
		return nil, nil
	}
	for _, currentIndex := range currentIndices {
		if strings.TrimSpace(currentIndex) == oldIndex {
			return nil, [][2]string{{oldIndex, newIndex}}
		}
	}
	return [][2]string{{oldIndex, newIndex}}, nil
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
	return findConfigAuthIndex(apiKeyConfigAuthIndices(entries, kind, liveIndexByID), target)
}

func findVertexConfigIndexByAuthIndex(entries []config.VertexCompatKey, target string, liveIndexByID map[string]string) int {
	return findConfigAuthIndex(vertexConfigAuthIndices(entries, liveIndexByID), target)
}

func findConfigAuthIndex(indices []string, target string) int {
	target = strings.TrimSpace(target)
	if target == "" || len(indices) == 0 {
		return -1
	}
	for i, authIndex := range indices {
		if authIndex == target {
			return i
		}
	}
	return -1
}

func (h *Handler) liveAuthIndexByID() map[string]string {
	if h == nil {
		return map[string]string{}
	}
	h.mu.Lock()
	manager := h.authManager
	h.mu.Unlock()
	return liveAuthIndexFromManager(manager)
}

func yamlMapScalar(node *yaml.Node, key string) string {
	if node == nil || node.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return strings.TrimSpace(node.Content[i+1].Value)
		}
	}
	return ""
}

func setMapScalar(mapping *yaml.Node, key, value string) {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content[i+1].Value = value
			mapping.Content[i+1].Tag = "!!str"
			mapping.Content[i+1].Kind = yaml.ScalarNode
			return
		}
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value},
	)
}

func deleteMapKey(mapping *yaml.Node, key string) bool {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			mapping.Content = append(mapping.Content[:i], mapping.Content[i+2:]...)
			return true
		}
	}
	return false
}

func stripAPIKeysAuthIndexesFromGroup(group *yaml.Node) {
	if group == nil || group.Kind != yaml.MappingNode {
		return
	}
	deleteMapKey(group, "auth_index")
	deleteMapKey(group, "auth-index")
	keysNode := configV8Node(group, []string{"keys"})
	if keysNode != nil && keysNode.Kind == yaml.SequenceNode {
		for _, keyNode := range keysNode.Content {
			if keyNode != nil && keyNode.Kind == yaml.MappingNode {
				deleteMapKey(keyNode, "auth_index")
				deleteMapKey(keyNode, "auth-index")
			}
		}
	}
}

func stripAPIKeysAuthIndexesFromGroups(groupsNode *yaml.Node) {
	if groupsNode == nil {
		return
	}
	if groupsNode.Kind == yaml.SequenceNode {
		for _, group := range groupsNode.Content {
			stripAPIKeysAuthIndexesFromGroup(group)
		}
	} else if groupsNode.Kind == yaml.MappingNode {
		stripAPIKeysAuthIndexesFromGroup(groupsNode)
	}
}

func stripAPIKeysAuthIndexesFromProvidersMap(apiKeysNode *yaml.Node) {
	if apiKeysNode == nil || apiKeysNode.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(apiKeysNode.Content); i += 2 {
		stripAPIKeysAuthIndexesFromGroups(apiKeysNode.Content[i+1])
	}
}

func stripAPIKeysAuthIndexesFromRoot(root *yaml.Node) {
	if root == nil || root.Kind != yaml.MappingNode {
		return
	}
	apiKeysNode := configV8Node(root, []string{"api-keys"})
	if apiKeysNode != nil {
		stripAPIKeysAuthIndexesFromProvidersMap(apiKeysNode)
	}
}

func stripAPIKeysAuthIndexesFromUpdate(parts []string, update *yaml.Node) {
	if update == nil || len(update.Content) == 0 {
		return
	}
	node := update.Content[0]
	if len(parts) == 0 {
		stripAPIKeysAuthIndexesFromRoot(node)
		return
	}
	if parts[0] != "api-keys" {
		return
	}
	if len(parts) == 1 {
		stripAPIKeysAuthIndexesFromProvidersMap(node)
		return
	}
	stripAPIKeysAuthIndexesFromGroups(node)
}

func yamlMapScalarPresent(node *yaml.Node, key string) (string, bool) {
	if node == nil || node.Kind != yaml.MappingNode {
		return "", false
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			if node.Content[i+1].Tag == "!!null" {
				return "", false
			}
			return strings.TrimSpace(node.Content[i+1].Value), true
		}
	}
	return "", false
}

func yamlMapHeadersPresent(node *yaml.Node, key string) (map[string]string, bool) {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, false
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			if node.Content[i+1].Tag == "!!null" {
				return nil, false
			}
			var h map[string]string
			if errDecode := node.Content[i+1].Decode(&h); errDecode == nil {
				return h, true
			}
			return nil, false
		}
	}
	return nil, false
}

func resolveInheritedScalar(keyNode, groupNode *yaml.Node, field string) string {
	if val, ok := yamlMapScalarPresent(keyNode, field); ok {
		return val
	}
	if val, ok := yamlMapScalarPresent(groupNode, field); ok {
		return val
	}
	return ""
}

func resolveInheritedHeaders(keyNode, groupNode *yaml.Node, field string) map[string]string {
	if h, ok := yamlMapHeadersPresent(keyNode, field); ok {
		return h
	}
	if h, ok := yamlMapHeadersPresent(groupNode, field); ok {
		return h
	}
	return nil
}

func yamlMapNodePresent(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			valNode := node.Content[i+1]
			if valNode == nil || valNode.Tag == "!!null" {
				return nil
			}
			return valNode
		}
	}
	return nil
}

func resolveInheritedConnectionPool(keyNode, groupNode *yaml.Node) *config.ProxyConnectionPoolConfig {
	groupPoolNode := yamlMapNodePresent(groupNode, "connection-pool")
	keyPoolNode := yamlMapNodePresent(keyNode, "connection-pool")
	if groupPoolNode == nil && keyPoolNode == nil {
		return nil
	}
	mergedNode := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if groupPoolNode != nil && groupPoolNode.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(groupPoolNode.Content); i += 2 {
			if groupPoolNode.Content[i+1].Tag == "!!null" {
				continue
			}
			mergedNode.Content = append(mergedNode.Content, groupPoolNode.Content[i], groupPoolNode.Content[i+1])
		}
	}
	if keyPoolNode != nil && keyPoolNode.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(keyPoolNode.Content); i += 2 {
			if keyPoolNode.Content[i+1].Tag == "!!null" {
				continue
			}
			field := keyPoolNode.Content[i].Value
			replaced := false
			for j := 0; j+1 < len(mergedNode.Content); j += 2 {
				if mergedNode.Content[j].Value == field {
					mergedNode.Content[j+1] = keyPoolNode.Content[i+1]
					replaced = true
					break
				}
			}
			if !replaced {
				mergedNode.Content = append(mergedNode.Content, keyPoolNode.Content[i], keyPoolNode.Content[i+1])
			}
		}
	}
	var pool config.ProxyConnectionPoolConfig
	if errDecode := mergedNode.Decode(&pool); errDecode != nil {
		return nil
	}
	return &pool
}

func normalizeModelPrefixHelper(prefix string) string {
	trimmed := strings.TrimSpace(prefix)
	trimmed = strings.Trim(trimmed, "/")
	if trimmed == "" || strings.Contains(trimmed, "/") {
		return ""
	}
	return trimmed
}

func formatCredentialDedupKey(key, base, proxyURL, prefix string, headers map[string]string, pool *config.ProxyConnectionPoolConfig) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(key))
	b.WriteByte(0)
	b.WriteString(strings.TrimSpace(base))
	b.WriteByte(0)
	b.WriteString(strings.TrimSpace(proxyURL))
	b.WriteByte(0)
	b.WriteString(normalizeModelPrefixHelper(prefix))
	b.WriteByte(0)
	b.WriteString(config.FormatSortedHeaders(config.NormalizeHeaders(headers)))
	b.WriteByte(0)
	b.WriteString(config.FormatConnectionPoolDedupID(pool))
	return b.String()
}

func (h *Handler) injectV8APIKeyAuthIndexesLocked(root *yaml.Node, data []byte) {
	if h == nil || root == nil || root.Kind != yaml.MappingNode {
		return
	}
	apiKeysNode := configV8Node(root, []string{"api-keys"})
	if apiKeysNode == nil || apiKeysNode.Kind != yaml.MappingNode {
		return
	}

	cfg, errParse := config.ParseConfigBytes(data)
	if errParse != nil {
		cfg = h.cfg
	}
	if cfg == nil {
		return
	}

	synth := synthesizer.NewConfigSynthesizer()
	synthCtx := &synthesizer.SynthesisContext{
		Config:      cfg,
		Now:         time.Now(),
		IDGenerator: synthesizer.NewStableIDGenerator(),
	}
	auths, errSynth := synth.Synthesize(synthCtx)
	if errSynth != nil {
		return
	}

	liveIndexByID := liveAuthIndexFromManager(h.authManager)
	resolveAuthIndex := func(a *coreauth.Auth) string {
		if a == nil {
			return ""
		}
		if idx := strings.TrimSpace(liveIndexByID[a.ID]); idx != "" {
			return idx
		}
		return a.EnsureIndex()
	}

	authsByProvider := make(map[string][]*coreauth.Auth)
	for _, a := range auths {
		if a != nil {
			authsByProvider[a.Provider] = append(authsByProvider[a.Provider], a)
		}
	}

	providerAuthMap := make(map[string]map[string]string)
	for _, p := range []string{"gemini", "interactions", "vertex"} {
		providerAuthMap[p] = make(map[string]string)
	}

	for _, a := range authsByProvider["gemini"] {
		if a == nil || a.Attributes == nil {
			continue
		}
		idx, errConv := strconv.Atoi(a.Attributes["config_index"])
		if errConv != nil || idx < 0 || idx >= len(cfg.GeminiKey) {
			continue
		}
		e := cfg.GeminiKey[idx]
		key := formatCredentialDedupKey(e.APIKey, e.BaseURL, e.ProxyURL, e.Prefix, e.Headers, e.ConnectionPool)
		providerAuthMap["gemini"][key] = resolveAuthIndex(a)
	}
	for _, a := range authsByProvider["gemini-interactions"] {
		if a == nil || a.Attributes == nil {
			continue
		}
		idx, errConv := strconv.Atoi(a.Attributes["config_index"])
		if errConv != nil || idx < 0 || idx >= len(cfg.InteractionsKey) {
			continue
		}
		e := cfg.InteractionsKey[idx]
		key := formatCredentialDedupKey(e.APIKey, e.BaseURL, e.ProxyURL, e.Prefix, e.Headers, e.ConnectionPool)
		providerAuthMap["interactions"][key] = resolveAuthIndex(a)
	}
	for _, a := range authsByProvider["vertex"] {
		if a == nil || a.Attributes == nil {
			continue
		}
		idx, errConv := strconv.Atoi(a.Attributes["config_index"])
		if errConv != nil || idx < 0 || idx >= len(cfg.VertexCompatAPIKey) {
			continue
		}
		e := cfg.VertexCompatAPIKey[idx]
		key := strings.TrimSpace(e.APIKey) + "|" + strings.TrimSpace(e.BaseURL) + "\x00" + config.FormatConnectionPoolDedupID(e.ConnectionPool)
		providerAuthMap["vertex"][key] = resolveAuthIndex(a)
	}

	authByConfigIndex := make(map[string]map[string]*coreauth.Auth)
	for _, p := range []string{"codex", "claude", "xai", "meta"} {
		authByConfigIndex[p] = make(map[string]*coreauth.Auth)
		for _, a := range authsByProvider[p] {
			if a != nil && a.Attributes != nil {
				authByConfigIndex[p][a.Attributes["config_index"]] = a
			}
		}
	}

	for i := 0; i+1 < len(apiKeysNode.Content); i += 2 {
		providerName := strings.TrimSpace(apiKeysNode.Content[i].Value)
		groupsNode := apiKeysNode.Content[i+1]
		if groupsNode == nil || groupsNode.Kind != yaml.SequenceNode {
			continue
		}

		if providerName == "openai-compatibility" {
			validGroupIdx := 0
			for _, group := range groupsNode.Content {
				if group == nil || group.Kind != yaml.MappingNode {
					continue
				}
				groupBase := strings.TrimSpace(yamlMapScalar(group, "base-url"))
				if groupBase == "" {
					continue
				}
				targetGroupIdxStr := strconv.Itoa(validGroupIdx)
				validGroupIdx++

				isOpenAICompatAuth := func(a *coreauth.Auth) bool {
					if a == nil || a.Attributes == nil {
						return false
					}
					if a.Attributes["config_index"] != targetGroupIdxStr {
						return false
					}
					return a.Provider == "openai-compatibility" || strings.HasPrefix(a.Provider, "openai-compatible-")
				}

				keysNode := configV8Node(group, []string{"keys"})
				if keysNode == nil || keysNode.Kind != yaml.SequenceNode || len(keysNode.Content) == 0 {
					for _, a := range auths {
						if isOpenAICompatAuth(a) && a.Attributes["api_key"] == "" {
							if idx := resolveAuthIndex(a); idx != "" {
								setMapScalar(group, "auth_index", idx)
							}
							break
						}
					}
					continue
				}

				var groupAuths []*coreauth.Auth
				for _, a := range auths {
					if isOpenAICompatAuth(a) {
						groupAuths = append(groupAuths, a)
					}
				}

				for kIdx, keyNode := range keysNode.Content {
					if keyNode == nil || keyNode.Kind != yaml.MappingNode {
						continue
					}
					if kIdx < len(groupAuths) {
						if idx := resolveAuthIndex(groupAuths[kIdx]); idx != "" {
							setMapScalar(keyNode, "auth_index", idx)
						}
					}
				}
			}
			continue
		}

		if providerName == "claude" {
			rawIdx := 0
			for _, group := range groupsNode.Content {
				if group == nil || group.Kind != yaml.MappingNode {
					continue
				}
				groupBase := strings.TrimSpace(yamlMapScalar(group, "base-url"))
				keysNode := configV8Node(group, []string{"keys"})
				if keysNode == nil || keysNode.Kind != yaml.SequenceNode {
					continue
				}
				for _, keyNode := range keysNode.Content {
					if keyNode == nil || keyNode.Kind != yaml.MappingNode {
						continue
					}
					apiKey := strings.TrimSpace(yamlMapScalar(keyNode, "api-key"))
					targetIdx := strconv.Itoa(rawIdx)
					rawIdx++
					if apiKey == "" && groupBase == "" {
						continue
					}
					if a := authByConfigIndex["claude"][targetIdx]; a != nil {
						if idx := resolveAuthIndex(a); idx != "" {
							setMapScalar(keyNode, "auth_index", idx)
						}
					}
				}
			}
			continue
		}

		if providerName == "codex" || providerName == "xai" {
			validIdx := 0
			for _, group := range groupsNode.Content {
				if group == nil || group.Kind != yaml.MappingNode {
					continue
				}
				groupBase := strings.TrimSpace(yamlMapScalar(group, "base-url"))
				if groupBase == "" {
					continue
				}
				keysNode := configV8Node(group, []string{"keys"})
				if keysNode == nil || keysNode.Kind != yaml.SequenceNode {
					continue
				}
				for _, keyNode := range keysNode.Content {
					if keyNode == nil || keyNode.Kind != yaml.MappingNode {
						continue
					}
					targetIdx := strconv.Itoa(validIdx)
					validIdx++
					if a := authByConfigIndex[providerName][targetIdx]; a != nil {
						if idx := resolveAuthIndex(a); idx != "" {
							setMapScalar(keyNode, "auth_index", idx)
						}
					}
				}
			}
			continue
		}

		if providerName == "meta" {
			validIdx := 0
			for _, group := range groupsNode.Content {
				if group == nil || group.Kind != yaml.MappingNode {
					continue
				}
				keysNode := configV8Node(group, []string{"keys"})
				if keysNode == nil || keysNode.Kind != yaml.SequenceNode {
					continue
				}
				for _, keyNode := range keysNode.Content {
					if keyNode == nil || keyNode.Kind != yaml.MappingNode {
						continue
					}
					apiKey := strings.TrimSpace(yamlMapScalar(keyNode, "api-key"))
					if apiKey == "" || strings.HasPrefix(apiKey, "dca:") {
						continue
					}
					targetIdx := strconv.Itoa(validIdx)
					validIdx++
					if a := authByConfigIndex["meta"][targetIdx]; a != nil {
						if idx := resolveAuthIndex(a); idx != "" {
							setMapScalar(keyNode, "auth_index", idx)
						}
					}
				}
			}
			continue
		}

		for _, group := range groupsNode.Content {
			if group == nil || group.Kind != yaml.MappingNode {
				continue
			}
			groupBase := strings.TrimSpace(yamlMapScalar(group, "base-url"))
			keysNode := configV8Node(group, []string{"keys"})
			if keysNode == nil || keysNode.Kind != yaml.SequenceNode {
				continue
			}
			for _, keyNode := range keysNode.Content {
				if keyNode == nil || keyNode.Kind != yaml.MappingNode {
					continue
				}
				apiKey := strings.TrimSpace(yamlMapScalar(keyNode, "api-key"))
				pool := resolveInheritedConnectionPool(keyNode, group)
				if providerName == "vertex" {
					vertexKey := apiKey + "|" + groupBase + "\x00" + config.FormatConnectionPoolDedupID(pool)
					if idx, ok := providerAuthMap["vertex"][vertexKey]; ok {
						setMapScalar(keyNode, "auth_index", idx)
					}
					continue
				}

				proxyURL := resolveInheritedScalar(keyNode, group, "proxy-url")
				prefix := resolveInheritedScalar(keyNode, group, "prefix")
				headers := resolveInheritedHeaders(keyNode, group, "headers")
				dedupKey := formatCredentialDedupKey(apiKey, groupBase, proxyURL, prefix, headers, pool)
				if idx, ok := providerAuthMap[providerName][dedupKey]; ok {
					setMapScalar(keyNode, "auth_index", idx)
				}
			}
		}
	}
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
			idParts := []string{key, base, proxyURL, prefix, config.FormatSortedHeaders(entry.Headers)}
			if poolID := config.FormatConnectionPoolDedupID(entry.ConnectionPool); poolID != "" {
				idParts = append(idParts, poolID)
			}
			id, _ := idGen.Next("meta:apikey", idParts...)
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
