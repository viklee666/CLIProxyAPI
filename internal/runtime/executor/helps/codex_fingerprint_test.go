package helps

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/google/uuid"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
)

func fingerprintOAuthAuth(accountID string) *cliproxyauth.Auth {
	return &cliproxyauth.Auth{
		ID:       "credential-" + accountID,
		Provider: "codex",
		Metadata: map[string]any{"account_id": accountID, "access_token": "token"},
	}
}

func fingerprintRequestBody(t *testing.T, session, cacheKey string) []byte {
	t.Helper()
	body, errEncode := json.Marshal(map[string]any{
		"model": "gpt-5.4", "prompt_cache_key": cacheKey,
		"input": []any{map[string]any{"role": "user", "content": "keep my prompt"}},
		"client_metadata": map[string]any{
			"session_id": session, "thread_id": "old-thread", "turn_id": "old-turn",
			"x-codex-installation-id": "old-installation", "x-codex-window-id": "old-window",
			"x-codex-turn-metadata": `{"sandbox":"workspace","installation_id":"old-installation","turn_id":"old-turn"}`,
			"custom":                "keep", "large_number": json.Number("9007199254740993"),
		},
	})
	if errEncode != nil {
		t.Fatal(errEncode)
	}
	return body
}

func TestApplyCodexFingerprintNoop(t *testing.T) {
	for _, mode := range []string{"", "off", "invalid"} {
		cfg := &config.Config{Codex: config.CodexConfig{FingerprintMode: mode}}
		for _, auth := range []*cliproxyauth.Auth{nil, fingerprintOAuthAuth("account-a")} {
			body := fingerprintRequestBody(t, "client", "client")
			headers := http.Header{"session-id": {"client"}}
			before := headers.Clone()
			got, errApply := ApplyCodexFingerprint(cfg, auth, body, body, headers, nil)
			if errApply != nil || !bytes.Equal(got, body) || !reflect.DeepEqual(headers, before) {
				t.Fatalf("mode=%q changed request or failed: %s %v %v", mode, got, headers, errApply)
			}
		}
	}
	cfg := &config.Config{Codex: config.CodexConfig{FingerprintMode: config.CodexFingerprintFull}}
	for _, body := range [][]byte{nil, []byte(`[]`), []byte(`"scalar"`)} {
		headers := http.Header{}
		got, errApply := ApplyCodexFingerprint(cfg, fingerprintOAuthAuth("account-a"), body, body, headers, nil)
		if errApply != nil || !bytes.Equal(got, body) || len(headers) != 0 {
			t.Fatalf("non-object request changed: %s, %v", got, errApply)
		}
	}
}

func TestApplyCodexFingerprintModes(t *testing.T) {
	for _, mode := range []string{config.CodexFingerprintDevice, config.CodexFingerprintSession, config.CodexFingerprintFull} {
		t.Run(mode, func(t *testing.T) {
			cfg := &config.Config{Codex: config.CodexConfig{FingerprintMode: mode}}
			auth := fingerprintOAuthAuth("account-a")
			body := fingerprintRequestBody(t, "client-a", "client-a")
			original := bytes.Clone(body)
			clientHeaders := http.Header{"Session-Id": {"client-a"}}
			headers := http.Header{
				"session-id": {"old"}, "Session-Id": {"conflicting"}, "SESSION_ID": {"old-alias"},
				"X-Codex-Turn-Metadata": {`{"sandbox":"workspace","installation_id":"old-installation","turn_id":"old-turn"}`},
				"Conversation_id":       {"old-conversation"}, "Thread-Id": {"old-thread"},
				"User-Agent": {"custom-client"}, "Originator": {"custom-origin"}, "Authorization": {"Bearer token"},
			}
			got, errApply := ApplyCodexFingerprint(cfg, auth, original, body, headers, clientHeaders)
			if errApply != nil {
				t.Fatal(errApply)
			}
			if !bytes.Equal(body, original) || clientHeaders.Get("Session-Id") != "client-a" {
				t.Fatal("mutated source payload or downstream headers")
			}
			installation := ojson.GetBytes(got, "client_metadata.x-codex-installation-id").String()
			if _, errParse := uuid.Parse(installation); errParse != nil || installation != headers.Get("X-Codex-Installation-Id") {
				t.Fatalf("installation mismatch: %s %v", got, headers)
			}
			bodyMetadata := ojson.GetBytes(got, "client_metadata.x-codex-turn-metadata").String()
			headerMetadata := headers.Get("X-Codex-Turn-Metadata")
			if ojson.Get(bodyMetadata, "installation_id").String() != installation || ojson.Get(headerMetadata, "installation_id").String() != installation {
				t.Fatal("embedded installation IDs diverged")
			}
			if ojson.GetBytes(got, "input").Raw != ojson.GetBytes(body, "input").Raw || ojson.GetBytes(got, "client_metadata.large_number").Raw != "9007199254740993" || ojson.GetBytes(got, "client_metadata.custom").String() != "keep" {
				t.Fatalf("unrelated fields changed: %s", got)
			}
			if headers.Get("User-Agent") != "custom-client" || headers.Get("Originator") != "custom-origin" || headers.Get("Authorization") != "Bearer token" {
				t.Fatal("identity convergence changed client/auth policy")
			}
			if mode == config.CodexFingerprintDevice {
				if ojson.GetBytes(got, "client_metadata.session_id").String() != "client-a" || ojson.GetBytes(got, "prompt_cache_key").String() != "client-a" || headers.Get("Thread-Id") != "old-thread" {
					t.Fatal("device mode changed session/thread/cache identity")
				}
				return
			}
			session := ojson.GetBytes(got, "client_metadata.session_id").String()
			thread := ojson.GetBytes(got, "client_metadata.thread_id").String()
			turn := ojson.GetBytes(got, "client_metadata.turn_id").String()
			if session != headers.Get("Session-Id") || session != headers.Get("Session_id") || session != ojson.GetBytes(got, "prompt_cache_key").String() {
				t.Fatalf("session/cache IDs diverged: %s %v", got, headers)
			}
			if thread != headers.Get("Thread-Id") || thread != headers.Get("X-Client-Request-Id") || thread != headers.Get("Conversation_id") || headers.Get("X-Codex-Window-Id") != thread+":0" {
				t.Fatal("thread/window IDs diverged")
			}
			if (session == thread) != (mode == config.CodexFingerprintFull) {
				t.Fatal("wrong convergence strength")
			}
			for _, metadata := range []string{bodyMetadata, headerMetadata} {
				if ojson.Get(metadata, "session_id").String() != session || ojson.Get(metadata, "thread_id").String() != thread || ojson.Get(metadata, "turn_id").String() != turn || ojson.Get(metadata, "window_id").String() != thread+":0" || ojson.Get(metadata, "sandbox").String() != "workspace" || ojson.Get(metadata, "turn_started_at_unix_ms").Int() <= 0 {
					t.Fatalf("embedded metadata mismatch: %s", metadata)
				}
			}
			if _, exists := headers["session-id"]; exists {
				t.Fatal("case-variant header left behind")
			}
		})
	}
}

func TestApplyCodexFingerprintStableAcrossClientsCredentialsAndTokenRefresh(t *testing.T) {
	for _, mode := range []string{config.CodexFingerprintSession, config.CodexFingerprintFull} {
		cfg := &config.Config{Codex: config.CodexConfig{FingerprintMode: mode}}
		apply := func(auth *cliproxyauth.Auth, client string) http.Header {
			body := fingerprintRequestBody(t, client, "explicit-cache-scope")
			headers := http.Header{}
			got, errApply := ApplyCodexFingerprint(cfg, auth, body, body, headers, http.Header{"Session-Id": {client}})
			if errApply != nil {
				t.Fatal(errApply)
			}
			if ojson.GetBytes(got, "prompt_cache_key").String() != "explicit-cache-scope" {
				t.Fatal("explicit cache scope was overwritten")
			}
			return headers
		}
		a := apply(fingerprintOAuthAuth("account-a"), "client-a")
		duplicate := fingerprintOAuthAuth("account-a")
		duplicate.ID = "another-file-for-the-same-account"
		duplicate.Metadata["access_token"] = "refreshed-token"
		b := apply(duplicate, "client-b")
		repeat := apply(duplicate, "client-a")
		other := apply(fingerprintOAuthAuth("account-b"), "client-a")
		for _, key := range []string{"Session-Id", "X-Codex-Installation-Id"} {
			if a.Get(key) == "" || a.Get(key) != b.Get(key) || a.Get(key) != repeat.Get(key) || a.Get(key) == other.Get(key) {
				t.Fatalf("mode=%s unstable/cross-account %s: %v %v %v", mode, key, a, b, other)
			}
		}
		if a.Get("Thread-Id") != repeat.Get("Thread-Id") || (a.Get("Thread-Id") == b.Get("Thread-Id")) != (mode == config.CodexFingerprintFull) {
			t.Fatalf("mode=%s wrong thread isolation", mode)
		}
	}
}

func TestApplyCodexFingerprintSkipsOtherCredentials(t *testing.T) {
	cfg := &config.Config{Codex: config.CodexConfig{FingerprintMode: config.CodexFingerprintFull}}
	for _, auth := range []*cliproxyauth.Auth{
		{ID: "api", Provider: "codex", Attributes: map[string]string{cliproxyauth.AttributeAPIKey: "sk-test"}, Metadata: map[string]any{"access_token": "legacy-token"}},
		{ID: "agent", Provider: "codex", Metadata: map[string]any{"auth_kind": cliproxyauth.AuthKindAgentIdentity, "access_token": "legacy-token"}},
		{ID: "other", Provider: "claude", Metadata: map[string]any{"access_token": "token"}},
		{Provider: "codex", Metadata: map[string]any{"access_token": "token"}},
	} {
		body := []byte(`{"client_metadata":{"session_id":"client"}}`)
		headers := http.Header{}
		got, errApply := ApplyCodexFingerprint(cfg, auth, body, body, headers, nil)
		if errApply != nil || !bytes.Equal(got, body) || len(headers) != 0 {
			t.Fatalf("ineligible auth changed: %s %v %v", got, headers, errApply)
		}
	}
}

func TestApplyCodexFingerprintMalformedMetadata(t *testing.T) {
	cfg := &config.Config{Codex: config.CodexConfig{FingerprintMode: config.CodexFingerprintSession}}
	for _, raw := range []string{`null`, `[]`, `false`, `1`, `"invalid"`} {
		body := []byte(`{"client_metadata":{"x-codex-turn-metadata":` + string(mustFingerprintJSON(t, raw)) + `}}`)
		headers := http.Header{"X-Codex-Turn-Metadata": {raw}}
		got, errApply := ApplyCodexFingerprint(cfg, fingerprintOAuthAuth("a"), body, body, headers, nil)
		if errApply != nil {
			t.Fatal(errApply)
		}
		bodyMetadata := ojson.GetBytes(got, "client_metadata.x-codex-turn-metadata").String()
		if !ojson.Parse(bodyMetadata).IsObject() || bodyMetadata != headers.Get("X-Codex-Turn-Metadata") {
			t.Fatalf("malformed metadata not repaired coherently: %s %v", got, headers)
		}
	}
	for _, raw := range []string{`null`, `[]`, `"invalid"`} {
		body := []byte(`{"client_metadata":` + raw + `}`)
		got, errApply := ApplyCodexFingerprint(cfg, fingerprintOAuthAuth("a"), body, body, http.Header{}, nil)
		if errApply != nil || ojson.GetBytes(got, "client_metadata.session_id").String() == "" {
			t.Fatalf("non-object client_metadata not rebuilt: %s %v", got, errApply)
		}
	}
}

func mustFingerprintJSON(t *testing.T, value string) []byte {
	t.Helper()
	encoded, errEncode := json.Marshal(value)
	if errEncode != nil {
		t.Fatal(errEncode)
	}
	return encoded
}

func TestApplyCodexFingerprintHTTPRequestAndConcurrentRequests(t *testing.T) {
	cfg := &config.Config{Codex: config.CodexConfig{FingerprintMode: config.CodexFingerprintSession}}
	auth := fingerprintOAuthAuth("a")
	body := fingerprintRequestBody(t, "client", "client")
	before := bytes.Clone(body)
	const count = 16
	results := make(chan string, count)
	var wg sync.WaitGroup
	for range count {
		wg.Go(func() {
			req, errNew := http.NewRequest(http.MethodPost, "http://localhost/responses", bytes.NewReader(body))
			if errNew != nil {
				t.Error(errNew)
				return
			}
			updated, errApply := ApplyCodexFingerprintHTTPRequest(cfg, auth, req, body, body, nil)
			if errApply != nil {
				t.Error(errApply)
				return
			}
			serialized, errRead := io.ReadAll(req.Body)
			if errRead != nil || !bytes.Equal(updated, serialized) || req.ContentLength != int64(len(updated)) {
				t.Errorf("HTTP body/length mismatch: %v", errRead)
			}
			replay, errReplay := req.GetBody()
			if errReplay != nil {
				t.Error(errReplay)
				return
			}
			replayed, errReadReplay := io.ReadAll(replay)
			if errClose := replay.Close(); errClose != nil {
				t.Error(errClose)
			}
			if errReadReplay != nil || !bytes.Equal(updated, replayed) {
				t.Errorf("HTTP replay body mismatch: %v", errReadReplay)
			}
			results <- req.Header.Get("Session-Id")
			if strings.Contains(string(updated), "codex:fingerprint") || strings.Contains(string(updated), "account:a") {
				t.Error("derivation input leaked upstream")
			}
		})
	}
	wg.Wait()
	close(results)
	want := ""
	for got := range results {
		if got == "" || (want != "" && want != got) {
			t.Fatal("concurrent account IDs diverged")
		}
		want = got
	}
	if !bytes.Equal(body, before) {
		t.Fatal("concurrent requests mutated shared payload")
	}
}
