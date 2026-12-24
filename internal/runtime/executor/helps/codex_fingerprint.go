package helps

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/MoeForge/moego/ojson"
	"github.com/google/uuid"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

// CodexFingerprintEnabled excludes API keys and Agent Identity credentials even
// when they happen to carry legacy OAuth metadata.
func CodexFingerprintEnabled(cfg *config.Config, auth *cliproxyauth.Auth) bool {
	return cfg != nil && cfg.Codex.FingerprintModeValue() != config.CodexFingerprintOff &&
		auth != nil && strings.EqualFold(strings.TrimSpace(auth.Provider), "codex") &&
		auth.AuthKind() == cliproxyauth.AuthKindOAuth && !cliproxyauth.IsAgentIdentityAuth(auth) &&
		strings.TrimSpace(auth.ReadAttribute(cliproxyauth.AttributeAPIKey)) == "" && codexFingerprintAccount(auth) != ""
}

// codexFingerprintAccount never depends on access/refresh tokens or downstream
// users. Duplicate credentials for the same account therefore share an identity.
func codexFingerprintAccount(auth *cliproxyauth.Auth) string {
	for _, key := range []string{"account_id", "chatgpt_account_id"} {
		if value := strings.TrimSpace(auth.ReadMetadataString(key)); value != "" {
			return "account:" + value
		}
	}
	if value := strings.TrimSpace(auth.ID); value != "" {
		return "credential:" + value
	}
	return ""
}

// codexFingerprintUUID derives stable UUID-shaped identifiers without putting
// account IDs, credential IDs, or the derivation namespace on the wire.
func codexFingerprintUUID(account, kind, source string) string {
	sum := sha256.Sum256([]byte("codex:fingerprint:v1\x00" + account + "\x00" + kind + "\x00" + source))
	var id uuid.UUID
	copy(id[:], sum[:16])
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return id.String()
}

func codexFingerprintHeader(headers http.Header, key string) string {
	if value := strings.TrimSpace(headers.Get(key)); value != "" {
		return value
	}
	for existing, values := range headers {
		if strings.EqualFold(existing, key) && len(values) > 0 {
			return strings.TrimSpace(values[0])
		}
	}
	return ""
}

func setCodexFingerprintHeader(headers http.Header, key, value string) {
	for existing := range headers {
		if strings.EqualFold(existing, key) {
			delete(headers, existing)
		}
	}
	headers.Set(key, value)
}

func codexFingerprintClientSession(headers http.Header, original, body []byte) string {
	for _, key := range []string{"Session-Id", "Session_id", "Thread-Id"} {
		if value := codexFingerprintHeader(headers, key); value != "" {
			return value
		}
	}
	for _, payload := range [][]byte{original, body} {
		for _, path := range []string{"client_metadata.session_id", "prompt_cache_key"} {
			if value := strings.TrimSpace(ojson.GetBytes(payload, path).String()); value != "" {
				return value
			}
		}
	}
	return ""
}

func rewriteCodexFingerprintTurnMetadata(raw string, fields map[string]any) string {
	if strings.TrimSpace(raw) == "" {
		return raw
	}
	var metadata map[string]json.RawMessage
	if errDecode := json.Unmarshal([]byte(raw), &metadata); errDecode != nil || metadata == nil {
		metadata = make(map[string]json.RawMessage, len(fields))
	}
	for key, value := range fields {
		encoded, _ := json.Marshal(value) // All supplied values are strings or an int64 timestamp.
		metadata[key] = encoded
	}
	encoded, _ := json.Marshal(metadata)
	return string(encoded)
}

// ApplyCodexFingerprint rewrites only the outbound identity carriers, after
// provider/model headers and legacy identity-confuse have been resolved. One
// request-local set of IDs is shared by HTTP/WS headers and embedded metadata.
// Scheduling, replay caches and websocket ownership keep the original identity.
func ApplyCodexFingerprint(cfg *config.Config, auth *cliproxyauth.Auth, original, body []byte, headers, clientHeaders http.Header) ([]byte, error) {
	if !CodexFingerprintEnabled(cfg, auth) || !ojson.ParseBytes(body).IsObject() {
		return body, nil
	}
	account := codexFingerprintAccount(auth)
	mode := cfg.Codex.FingerprintModeValue()
	installationID := strings.TrimSpace(auth.ReadMetadataString("device_id"))
	if installationID == "" {
		installationID = codexFingerprintUUID(account, "installation", "")
	}

	// Only decode the small metadata object; do not re-encode prompts, tool
	// schemas or images in the rest of the request.
	metadata := make(map[string]json.RawMessage)
	if existing := ojson.GetBytes(body, "client_metadata"); existing.IsObject() {
		if errDecode := json.Unmarshal([]byte(existing.Raw), &metadata); errDecode != nil {
			return nil, fmt.Errorf("codex fingerprint: decode client_metadata: %w", errDecode)
		}
	}
	setMetadata := func(key, value string) {
		metadata[key], _ = json.Marshal(value)
	}
	setMetadata("x-codex-installation-id", installationID)
	fields := map[string]any{"installation_id": installationID}
	headerValues := map[string]string{"X-Codex-Installation-Id": installationID}
	promptCacheKey := ""
	if mode != config.CodexFingerprintDevice {
		sessionID := codexFingerprintUUID(account, "session", "")
		threadID := sessionID
		if mode == config.CodexFingerprintSession {
			if source := codexFingerprintClientSession(clientHeaders, original, body); source != "" {
				threadID = codexFingerprintUUID(account, "thread", source)
			}
		}
		turnID, errTurn := uuid.NewV7()
		if errTurn != nil {
			return nil, fmt.Errorf("codex fingerprint: generate turn ID: %w", errTurn)
		}
		windowID := threadID + ":0"
		for key, value := range map[string]string{
			"session_id": sessionID, "thread_id": threadID, "turn_id": turnID.String(), "x-codex-window-id": windowID,
		} {
			setMetadata(key, value)
		}
		fields["session_id"] = sessionID
		fields["thread_id"] = threadID
		fields["turn_id"] = turnID.String()
		fields["window_id"] = windowID
		fields["turn_started_at_unix_ms"] = time.Now().UnixMilli()
		for key, value := range map[string]string{
			"Session-Id": sessionID, "Session_id": sessionID, "Thread-Id": threadID,
			"X-Codex-Window-Id": windowID, "X-Client-Request-Id": threadID,
		} {
			headerValues[key] = value
		}
		if codexFingerprintHeader(headers, "Conversation_id") != "" {
			headerValues["Conversation_id"] = threadID
		}
		// Preserve explicit cache scopes. Only the native session-derived default
		// is coupled to the converged session, as in Sub2API.
		oldSession := ojson.GetBytes(body, "client_metadata.session_id").String()
		if oldSession != "" && ojson.GetBytes(body, "prompt_cache_key").String() == oldSession {
			promptCacheKey = sessionID
			if ojson.GetBytes(body, "client_metadata.x-codex-turn-metadata").Exists() || codexFingerprintHeader(headers, "X-Codex-Turn-Metadata") != "" {
				fields["prompt_cache_key"] = sessionID
			}
		}
	}
	if raw := ojson.GetBytes(body, "client_metadata.x-codex-turn-metadata"); raw.Type == ojson.String {
		setMetadata("x-codex-turn-metadata", rewriteCodexFingerprintTurnMetadata(raw.String(), fields))
	}
	encoded, errEncode := json.Marshal(metadata)
	if errEncode != nil {
		return nil, fmt.Errorf("codex fingerprint: encode client_metadata: %w", errEncode)
	}
	doc := ojson.NewDoc(body)
	if errSet := doc.SetRaw("client_metadata", string(encoded)); errSet != nil {
		return nil, fmt.Errorf("codex fingerprint: set client_metadata: %w", errSet)
	}
	if promptCacheKey != "" {
		if errSet := doc.Set("prompt_cache_key", promptCacheKey); errSet != nil {
			return nil, fmt.Errorf("codex fingerprint: set prompt_cache_key: %w", errSet)
		}
	}
	if headers != nil {
		if raw := codexFingerprintHeader(headers, "X-Codex-Turn-Metadata"); raw != "" {
			headerValues["X-Codex-Turn-Metadata"] = rewriteCodexFingerprintTurnMetadata(raw, fields)
		}
		for key, value := range headerValues {
			setCodexFingerprintHeader(headers, key, value)
		}
	}
	return doc.Bytes(), nil
}

// ApplyCodexFingerprintHTTPRequest keeps the serialized body, Content-Length,
// replayable body and request log payload in sync after final header overrides.
func ApplyCodexFingerprintHTTPRequest(cfg *config.Config, auth *cliproxyauth.Auth, req *http.Request, original, body []byte, clientHeaders http.Header) ([]byte, error) {
	if req == nil {
		return body, nil
	}
	updated, errApply := ApplyCodexFingerprint(cfg, auth, original, body, req.Header, clientHeaders)
	if errApply != nil {
		return nil, errApply
	}
	if !bytes.Equal(updated, body) {
		req.Body = io.NopCloser(bytes.NewReader(updated))
		req.ContentLength = int64(len(updated))
		req.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(updated)), nil }
	}
	return updated, nil
}

// ApplyCodexFingerprintDocHTTPRequest applies the same request-local identity
// overrides while keeping an ojson document as the source of the outbound body.
func ApplyCodexFingerprintDocHTTPRequest(cfg *config.Config, auth *cliproxyauth.Auth, req *http.Request, original []byte, doc *ojson.Doc, clientHeaders http.Header) error {
	if req == nil || doc == nil || !CodexFingerprintEnabled(cfg, auth) {
		return nil
	}
	before := doc.Bytes()
	updated, errApply := ApplyCodexFingerprint(cfg, auth, original, before, req.Header, clientHeaders)
	if errApply != nil {
		return errApply
	}
	if bytes.Equal(updated, before) {
		return nil
	}
	metadata := ojson.GetBytes(updated, "client_metadata")
	if metadata.Exists() {
		if errSet := doc.SetRaw("client_metadata", metadata.Raw); errSet != nil {
			return fmt.Errorf("codex fingerprint: update document metadata: %w", errSet)
		}
	}
	cacheKey := ojson.GetBytes(updated, "prompt_cache_key")
	if cacheKey.Exists() {
		if errSet := doc.SetRaw("prompt_cache_key", cacheKey.Raw); errSet != nil {
			return fmt.Errorf("codex fingerprint: update document prompt cache key: %w", errSet)
		}
	}
	SetOJSONDocRequestBody(req, doc)
	return nil
}
