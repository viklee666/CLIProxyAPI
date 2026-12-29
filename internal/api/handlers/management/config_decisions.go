package management

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

type decisionsKeyWithAuthIndex struct {
	config.DecisionsKey
	AuthIndex        string                  `json:"auth-index"`
	CredentialStatus *configCredentialStatus `json:"credential-status,omitempty"`
}

func decisionsConfigAuthIndices(entries []config.DecisionsKey, live map[string]string) []string {
	indices := make([]string, len(entries))
	for i, entry := range entries {
		indices[i] = apiKeyConfigAuthIndices([]config.DecisionsKey{entry}, entry.IDKind(), live)[0]
	}
	return indices
}

func (h *Handler) GetDecisionsKeys(c *gin.Context) {
	statuses, live := h.liveCredentialStatusByIndex(), h.liveAuthIndexByID()
	h.mu.Lock()
	defer h.mu.Unlock()
	indices := decisionsConfigAuthIndices(h.cfg.DecisionsKey, live)
	items := make([]decisionsKeyWithAuthIndex, len(h.cfg.DecisionsKey))
	for i, entry := range h.cfg.DecisionsKey {
		items[i] = decisionsKeyWithAuthIndex{DecisionsKey: entry, AuthIndex: indices[i], CredentialStatus: statuses[indices[i]]}
	}
	writeConfigCollectionPage(c, "decisions-api-key", items)
}

func (h *Handler) saveDecisionsKeysLocked(c *gin.Context, entries []config.DecisionsKey, live map[string]string) {
	if !validateConfigCollectionSize(c, len(entries)) {
		return
	}
	candidate := config.Config{DecisionsKey: entries}
	if errNormalize := candidate.NormalizeDecisionsKeys(); errNormalize != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": errNormalize.Error()})
		return
	}
	oldIndices := decisionsConfigAuthIndices(h.cfg.DecisionsKey, live)
	h.cfg.DecisionsKey = candidate.DecisionsKey
	newIndices := decisionsConfigAuthIndices(h.cfg.DecisionsKey, live)
	h.persistLockedWithCredentialChanges(c, authIndexRenames(oldIndices, newIndices), deletedAuthIndices(oldIndices, newIndices))
}

func (h *Handler) PostDecisionsKey(c *gin.Context) {
	var entry config.DecisionsKey
	if !bindConfigCollectionJSON(c, &entry) {
		return
	}
	if errNormalize := entry.Normalize(); errNormalize != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": errNormalize.Error()})
		return
	}
	live := h.liveAuthIndexByID()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, existing := range h.cfg.DecisionsKey {
		if existing.Protocol == entry.Protocol && existing.APIKey == entry.APIKey && existing.BaseURL == entry.BaseURL && existing.Prefix == entry.Prefix && existing.ProxyURL == entry.ProxyURL && config.FormatSortedHeaders(existing.Headers) == config.FormatSortedHeaders(entry.Headers) {
			c.JSON(http.StatusConflict, gin.H{"error": "item already exists"})
			return
		}
	}
	entries := append(append([]config.DecisionsKey(nil), h.cfg.DecisionsKey...), entry)
	h.saveDecisionsKeysLocked(c, entries, live)
}

func (h *Handler) PutDecisionsKeys(c *gin.Context) {
	body, ok := readConfigCollectionBody(c)
	if !ok {
		return
	}
	var entries []config.DecisionsKey
	if errArray := json.Unmarshal(body, &entries); errArray != nil {
		var envelope struct {
			Items []config.DecisionsKey `json:"items"`
		}
		if errObject := json.Unmarshal(body, &envelope); errObject != nil || envelope.Items == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "expected an array or an items array"})
			return
		}
		entries = envelope.Items
	}
	live := h.liveAuthIndexByID()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.saveDecisionsKeysLocked(c, entries, live)
}

func findDecisionsConfigIndex(entries []config.DecisionsKey, indices []string, index *int, authIndex, apiKey, baseURL, protocol *string) (int, error) {
	if index != nil {
		if *index >= 0 && *index < len(entries) {
			return *index, nil
		}
		return -1, fmt.Errorf("item not found")
	}
	matched := -1
	for i, entry := range entries {
		if authIndex != nil {
			if strings.TrimSpace(*authIndex) == "" || indices[i] != strings.TrimSpace(*authIndex) {
				continue
			}
		} else {
			if apiKey == nil || strings.TrimSpace(*apiKey) == "" || entry.APIKey != strings.TrimSpace(*apiKey) {
				continue
			}
			if baseURL != nil && entry.BaseURL != strings.TrimSpace(*baseURL) {
				continue
			}
			if protocol != nil && entry.Protocol != strings.ToLower(strings.TrimSpace(*protocol)) {
				continue
			}
		}
		if matched != -1 {
			return -1, fmt.Errorf("multiple items match; auth-index or index is required")
		}
		matched = i
	}
	if matched == -1 {
		return -1, fmt.Errorf("item not found")
	}
	return matched, nil
}

func (h *Handler) PatchDecisionsKey(c *gin.Context) {
	var request struct {
		Index          *int                       `json:"index"`
		Match          *string                    `json:"match"`
		MatchBaseURL   *string                    `json:"match-base-url"`
		MatchProtocol  *string                    `json:"match-protocol"`
		MatchAuthIndex *string                    `json:"match-auth-index"`
		Value          map[string]json.RawMessage `json:"value"`
	}
	if !bindConfigCollectionJSON(c, &request) {
		return
	}
	if request.Value == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "value must be an object"})
		return
	}
	live := h.liveAuthIndexByID()
	h.mu.Lock()
	defer h.mu.Unlock()
	indices := decisionsConfigAuthIndices(h.cfg.DecisionsKey, live)
	index, errFind := findDecisionsConfigIndex(h.cfg.DecisionsKey, indices, request.Index, request.MatchAuthIndex, request.Match, request.MatchBaseURL, request.MatchProtocol)
	if errFind != nil {
		status := http.StatusBadRequest
		if errFind.Error() == "item not found" {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": errFind.Error()})
		return
	}
	encoded, errMarshal := json.Marshal(h.cfg.DecisionsKey[index])
	if errMarshal != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unable to encode decisions provider"})
		return
	}
	var merged map[string]json.RawMessage
	if errDecode := json.Unmarshal(encoded, &merged); errDecode != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unable to decode decisions provider"})
		return
	}
	for key, value := range request.Value {
		merged[key] = value
	}
	encoded, errMarshal = json.Marshal(merged)
	if errMarshal != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid decisions provider patch"})
		return
	}
	var entry config.DecisionsKey
	if errDecode := json.Unmarshal(encoded, &entry); errDecode != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid decisions provider field type"})
		return
	}
	entries := append([]config.DecisionsKey(nil), h.cfg.DecisionsKey...)
	entries[index] = entry
	h.saveDecisionsKeysLocked(c, entries, live)
}

func (h *Handler) DeleteDecisionsKey(c *gin.Context) {
	var index *int
	if value, exists := c.GetQuery("index"); exists {
		parsed, errParse := strconv.Atoi(value)
		if errParse != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "index must be an integer"})
			return
		}
		index = &parsed
	}
	queryValue := func(name string) *string {
		value, exists := c.GetQuery(name)
		if !exists {
			return nil
		}
		return &value
	}
	live := h.liveAuthIndexByID()
	h.mu.Lock()
	defer h.mu.Unlock()
	indices := decisionsConfigAuthIndices(h.cfg.DecisionsKey, live)
	target, errFind := findDecisionsConfigIndex(h.cfg.DecisionsKey, indices, index, queryValue("auth-index"), queryValue("api-key"), queryValue("base-url"), queryValue("protocol"))
	if errFind != nil {
		status := http.StatusBadRequest
		if errFind.Error() == "item not found" {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": errFind.Error()})
		return
	}
	entries := append([]config.DecisionsKey(nil), h.cfg.DecisionsKey...)
	entries = append(entries[:target], entries[target+1:]...)
	h.saveDecisionsKeysLocked(c, entries, live)
}
