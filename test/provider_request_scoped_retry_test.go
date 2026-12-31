package test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/api/handlers/openai"
)

func TestConfiguredCodexResponsesHeaderPrecedence(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name, want := range map[string]string{"User-Agent": "provider/2.0", "Version": "provider-version"} {
			if values := r.Header.Values(name); len(values) != 1 || values[0] != want {
				t.Errorf("%s = %q, want only %q", name, values, want)
			}
		}
		http.Error(w, "mock rejection", http.StatusBadRequest)
	}))
	defer upstream.Close()
	cfg := "    codex-cloaking: false\n    headers:\n      uSeR-aGeNt: provider/2.0\n      VERSION: provider-version\n"
	base := newSingleAttemptProviderHandler(t, "codex", upstream.URL, cfg)
	handler := openai.NewOpenAIResponsesAPIHandler(base.BaseAPIHandler)
	for _, stream := range []bool{true, false} {
		out := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(out)
		body := fmt.Sprintf(`{"model":%q,"stream":%t,"input":"hello"}`, singleAttemptModel, stream)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
		c.Request.Header.Set("User-Agent", "client/1.0")
		c.Request.Header.Add("USER-AGENT", "client/1.1")
		c.Request.Header.Set("version", "client-version")
		handler.Responses(c)
		if out.Code != http.StatusBadRequest || !strings.Contains(out.Body.String(), "mock rejection") || c.Request.UserAgent() != "client/1.0" {
			t.Fatalf("stream=%v: status=%d original UA=%q", stream, out.Code, c.Request.UserAgent())
		}
	}
}

func TestConfiguredCodexProviderUserAgent(t *testing.T) {
	for _, policy := range []string{"", "    codex-cloaking: false\n", "    codex-cloaking: true\n"} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("policy=%q/stream=%t", strings.TrimSpace(policy), stream), func(t *testing.T) {
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if got := r.UserAgent(); got != "omp/19.4.0" {
						t.Errorf("upstream UA = %q", got)
					}
					if strings.Contains(policy, "false") && r.Header.Get("Originator") != "" {
						t.Error("unexpected forced Originator")
					}
					http.Error(w, "test rejection", http.StatusBadRequest)
				}))
				defer upstream.Close()
				cfg := policy + "    headers:\n      user-agent: omp/19.4.0\n"
				handler := newSingleAttemptProviderHandler(t, "codex", upstream.URL, cfg)
				if response := singleAttemptChatRequest(t, handler, stream); response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "test rejection") {
					t.Fatalf("unexpected response: %d %s", response.Code, response.Body.String())
				}
			})
		}
	}
}

func TestConfiguredCodexInterruptedResponses(t *testing.T) {
	for _, tc := range []struct {
		action    string
		successAt int
		status    int
	}{
		{"stop", 3, 200},
		{"stop", 0, 502},
		{"continue", 4, 200},
	} {
		t.Run(fmt.Sprintf("%s/successAt=%d", tc.action, tc.successAt), func(t *testing.T) {
			var mu sync.Mutex
			var attempts []string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				attempts = append(attempts, r.Header.Get("Authorization"))
				n := len(attempts)
				mu.Unlock()
				w.Header().Set("Content-Type", "text/event-stream")
				send := func(data string) { _, _ = fmt.Fprintf(w, "data: %s\n\n", data) }
				send(fmt.Sprintf(`{"type":"response.created","response":{"id":"resp_%d"}}`, n))
				if n == tc.successAt {
					send(`{"type":"response.output_text.delta","delta":"success"}`)
					send(`{"type":"response.completed","response":{"status":"completed","output":[]}}`)
					return
				}
				send(`{"type":"response.output_text.delta","delta":"discard-me"}`)
				w.(http.Flusher).Flush()
				send(`{"type":"error","error":{"code":"upstream_http2_stream_error"}}`)
			}))
			defer upstream.Close()
			rules := fmt.Sprintf("    request-scoped-errors:\n      - status: 502\n        action: %s\n        retry-count: 10\n        stream-retry-count: 2\n", tc.action)
			base := newSingleAttemptProviderHandler(t, "codex", upstream.URL, rules)
			out := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(out)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(fmt.Sprintf(`{"model":%q,"stream":true,"input":"hello"}`, singleAttemptModel)))
			openai.NewOpenAIResponsesAPIHandler(base.BaseAPIHandler).Responses(c)
			mu.Lock()
			defer mu.Unlock()
			body := out.Body.String()
			if len(attempts) != max(tc.successAt, 3) || out.Code != tc.status || strings.Contains(body, "discard-me") || strings.Contains(body, "resp_1") || strings.Contains(body, "resp_2") {
				t.Fatalf("attempts=%d status=%d body=%s", len(attempts), out.Code, body)
			}
			if attempts[0] == "" || attempts[0] != attempts[1] || attempts[1] != attempts[2] || len(attempts) == 4 && attempts[2] == attempts[3] {
				t.Fatal("unexpected credential selection across interrupted attempts")
			}
			if tc.successAt == 0 && (strings.Contains(body, "response.created") || !strings.Contains(body, "upstream_unavailable")) {
				t.Fatalf("expected one terminal error: %s", body)
			}
			if tc.successAt > 0 && (strings.Count(body, "response.created") != 1 || !strings.Contains(body, "response.completed") || strings.Contains(body, "upstream_unavailable")) {
				t.Fatalf("expected only the successful response: %s", body)
			}
		})
	}
}

func TestConfiguredCodexContinueAfter429(t *testing.T) {
	for _, retries := range []int{0, 10} {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("retries=%d/stream=%t", retries, stream), func(t *testing.T) {
				var mu sync.Mutex
				var attempts []string
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					mu.Lock()
					attempts = append(attempts, r.Header.Get("Authorization"))
					mu.Unlock()
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusTooManyRequests)
					_, _ = w.Write([]byte(`{"error":{"message":"rate limited"}}`))
				}))
				defer upstream.Close()
				rules := fmt.Sprintf("    request-scoped-errors:\n      - status: 429\n        action: continue\n        retry-count: %d\n", retries)
				handler := newSingleAttemptProviderHandler(t, "codex", upstream.URL, rules)
				response := singleAttemptChatRequest(t, handler, stream)
				mu.Lock()
				defer mu.Unlock()
				if response.Code != http.StatusTooManyRequests || len(attempts) != 3*(retries+1) {
					t.Fatalf("status=%d attempts=%d, want 429 after %d attempts", response.Code, len(attempts), 3*(retries+1))
				}
				seen := make(map[string]bool)
				for i, key := range attempts {
					if i%(retries+1) == 0 {
						if key == "" || seen[key] {
							t.Fatalf("missing or repeated credential at attempt %d", i+1)
						}
						seen[key] = true
					} else if key != attempts[i-1] {
						t.Fatalf("switched credential early at attempt %d", i+1)
					}
				}
			})
		}
	}
}

func TestConfigProviderRequestScopedRetriesReachUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, provider := range []string{"openai-compatible", "openai-compatible-keyless", "claude", "codex", "xai", "meta", "gemini", "gemini-interactions", "vertex"} {
		for _, stream := range []bool{false, true} {
			for _, tc := range []struct {
				name         string
				status       int
				statusOnly   bool
				emptyBody    bool
				ruleOptions  string
				wantAttempts int
			}{
				{name: "unauthorized-five-retries", status: 401, ruleOptions: "        retry-count: 5\n", wantAttempts: 6},
				{name: "unavailable-five-retries", status: 503, ruleOptions: "        retry-count: 5\n", wantAttempts: 6},
				{name: "interval-without-count", status: 401, ruleOptions: "        retry-interval-seconds: 5\n", wantAttempts: 1},
				{name: "unmatched-body", status: 401, ruleOptions: "        retry-count: 5\n", wantAttempts: 1},
				{name: "status-only", status: 401, statusOnly: true, ruleOptions: "        retry-count: 5\n", wantAttempts: 6},
				{name: "status-only-empty-body", status: 401, statusOnly: true, emptyBody: true, ruleOptions: "        retry-count: 5\n", wantAttempts: 6},
				{name: "status-only-empty-arrays", status: 401, statusOnly: true, ruleOptions: "        retry-count: 5\n        match: []\n        match-regexr: []\n", wantAttempts: 6},
				{name: "status-only-blank-filters", status: 401, statusOnly: true, ruleOptions: "        retry-count: 5\n        match: [\"\", \"  \"]\n        match-regexr: [\"\"]\n", wantAttempts: 6},
			} {
				t.Run(fmt.Sprintf("%s/stream=%t/%s", provider, stream, tc.name), func(t *testing.T) {
					var attemptsMu sync.Mutex
					var attempts []string
					upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						attemptsMu.Lock()
						attempts = append(attempts, strings.Join([]string{r.Header.Get("Authorization"), r.Header.Get("X-Api-Key"), r.Header.Get("X-Goog-Api-Key"), r.URL.RawQuery}, "|"))
						attemptsMu.Unlock()
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(tc.status)
						if !tc.emptyBody {
							_, _ = w.Write([]byte(`{"error":{"message":"matched upstream rejection","type":"upstream_error"}}`))
						}
					}))
					defer upstream.Close()
					match := ""
					if !tc.statusOnly {
						text := "matched upstream rejection"
						if tc.name == "unmatched-body" {
							text = "a different error"
						}
						match = fmt.Sprintf("        match: [%q]\n", text)
					}
					rules := fmt.Sprintf("    request-scoped-errors:\n      - status: %d\n%s        action: stop\n%s", tc.status, match, tc.ruleOptions)
					handler := newSingleAttemptProviderHandler(t, provider, upstream.URL, rules)
					response := singleAttemptChatRequest(t, handler, stream)
					if response.Code != tc.status || !tc.emptyBody && !strings.Contains(response.Body.String(), "matched upstream rejection") {
						t.Fatalf("downstream status=%d body=%s, want original upstream error %d", response.Code, response.Body.String(), tc.status)
					}
					attemptsMu.Lock()
					defer attemptsMu.Unlock()
					if len(attempts) != tc.wantAttempts {
						t.Fatalf("upstream requests=%d, want %d", len(attempts), tc.wantAttempts)
					}
					for _, credential := range attempts[1:] {
						if credential != attempts[0] {
							t.Fatal("custom retry switched upstream credentials")
						}
					}
				})
			}
		}
	}
}
