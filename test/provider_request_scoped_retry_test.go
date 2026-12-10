package test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
)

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
