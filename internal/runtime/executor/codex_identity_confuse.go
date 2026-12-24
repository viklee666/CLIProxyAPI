package executor

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/MoeForge/moego/ojson"
	"github.com/google/uuid"
	"github.com/klauspost/compress/zstd"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

type codexIdentityConfuseState struct {
	enabled                bool
	authID                 string
	originalPromptCacheKey string
	promptCacheKey         string
}

func setCodexHTTPRequestBody(req *http.Request, body []byte) {
	if req == nil {
		return
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.ContentLength = int64(len(body))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body)), nil
	}
}

func setCodexHTTPRequestBodyWithExistingCompression(req *http.Request, body []byte) {
	if req == nil {
		return
	}
	if req.Header.Get("Content-Encoding") == "zstd" {
		if encoder, errEncoder := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault), zstd.WithEncoderConcurrency(1)); errEncoder == nil {
			compressed := encoder.EncodeAll(body, nil)
			encoder.Close()
			if len(compressed) < len(body) {
				setCodexHTTPRequestBody(req, compressed)
				req.Header.Set("Content-Encoding", "zstd")
				return
			}
		}
	}
	setCodexHTTPRequestBody(req, body)
	req.Header.Del("Content-Encoding")
}

func applyCodexIdentityConfuseBody(cfg *config.Config, auth *cliproxyauth.Auth, userPayload, rawJSON []byte, fingerprintEligible ...bool) ([]byte, codexIdentityConfuseState) {
	converge := len(fingerprintEligible) == 0 || fingerprintEligible[0]
	if (converge && helps.CodexFingerprintEnabled(cfg, auth)) || !codexIdentityConfuseEnabled(cfg) || auth == nil || strings.TrimSpace(auth.ID) == "" || len(rawJSON) == 0 {
		return rawJSON, codexIdentityConfuseState{}
	}

	state := codexIdentityConfuseState{enabled: true, authID: strings.TrimSpace(auth.ID)}
	doc := ojson.NewDoc(rawJSON)
	if !json.Valid(rawJSON) {
		return rawJSON, state
	}
	if key := strings.TrimSpace(ojson.GetBytesNoCopy(userPayload, "prompt_cache_key").String()); key != "" {
		state.originalPromptCacheKey = key
		state.promptCacheKey = codexIdentityConfuseUUID(auth.ID, "prompt-cache", key)
		_ = doc.Set("prompt_cache_key", state.promptCacheKey)
	}
	if installationID := strings.TrimSpace(ojson.GetBytesNoCopy(userPayload, "client_metadata.x-codex-installation-id").String()); installationID != "" {
		_ = doc.Set("client_metadata.x-codex-installation-id", codexIdentityConfuseUUID(auth.ID, "installation", installationID))
	}
	if state.promptCacheKey != "" {
		if windowID := strings.TrimSpace(doc.Get("client_metadata.x-codex-window-id").String()); windowID != "" {
			_ = doc.Set("client_metadata.x-codex-window-id", state.promptCacheKey+":0")
		}
	}
	if turnMetadata := strings.TrimSpace(doc.Get("client_metadata.x-codex-turn-metadata").String()); turnMetadata != "" {
		turnDoc := ojson.NewDoc([]byte(turnMetadata))
		if json.Valid([]byte(turnMetadata)) {
			if state.promptCacheKey != "" && turnDoc.Get("prompt_cache_key").Exists() {
				_ = turnDoc.Set("prompt_cache_key", state.promptCacheKey)
			}
			if turnID := strings.TrimSpace(turnDoc.Get("turn_id").String()); turnID != "" {
				_ = turnDoc.Set("turn_id", codexIdentityConfuseUUID(auth.ID, "turn", turnID))
			}
			if state.promptCacheKey != "" && turnDoc.Get("window_id").Exists() {
				_ = turnDoc.Set("window_id", state.promptCacheKey+":0")
			}
			_ = doc.Set("client_metadata.x-codex-turn-metadata", string(turnDoc.Bytes()))
		}
	}
	return doc.Bytes(), state
}

func codexIdentityConfuseEnabled(cfg *config.Config) bool {
	if cfg == nil || !cfg.Codex.IdentityConfuse {
		return false
	}
	strategy := strings.ToLower(strings.TrimSpace(cfg.Routing.Strategy))
	return cfg.Routing.SessionAffinity || strategy == "fill-first" || strategy == "fillfirst" || strategy == "ff"
}

func codexIdentityConfuseUUID(authID, kind, value string) string {
	name := strings.Join([]string{"cli-proxy-api", "codex", "identity-confuse", kind, strings.TrimSpace(authID), strings.TrimSpace(value)}, ":")
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(name)).String()
}

func applyCodexIdentityConfuseHeaders(headers http.Header, state *codexIdentityConfuseState) {
	if headers == nil || state == nil || !state.enabled || state.promptCacheKey == "" {
		return
	}
	setCodexSessionHeaderCasePreserved(headers, "Session-Id", state.promptCacheKey)
	if headerValueCaseInsensitive(headers, "Conversation_id") != "" {
		setHeaderCasePreserved(headers, "Conversation_id", state.promptCacheKey)
	}
	headers.Set("X-Client-Request-Id", state.promptCacheKey)
	headers.Set("Thread-Id", state.promptCacheKey)
	headers.Set("X-Codex-Window-Id", state.promptCacheKey+":0")
}

func replaceCodexIdentityResponsePayload(payload []byte, from, to string) []byte {
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if len(payload) == 0 || from == "" || to == "" || from == to || !bytes.Contains(payload, []byte(from)) {
		return payload
	}
	return bytes.ReplaceAll(payload, []byte(from), []byte(to))
}

func applyCodexIdentityConfuseResponsePayload(payload []byte, state codexIdentityConfuseState) []byte {
	return replaceCodexIdentityResponsePayload(payload, state.originalPromptCacheKey, state.promptCacheKey)
}

func applyCodexIdentityExposeResponsePayload(payload []byte, state codexIdentityConfuseState) []byte {
	return replaceCodexIdentityResponsePayload(payload, state.promptCacheKey, state.originalPromptCacheKey)
}
