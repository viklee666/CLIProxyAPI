package config

import (
	"gopkg.in/yaml.v3"
	"testing"
)

func TestRequestScopedRetryConfigRoundTrip(t *testing.T) {
	data := []byte(`codex-api-key:
  - api-key: key
    base-url: https://example.test
    request-scoped-errors:
      - status: 503
        match: [busy]
        action: continue
        retry-count: 2
        retry-interval-seconds: 3
vertex-api-key:
  - api-key: vertex-key
    request-scoped-errors:
      - status: 429
        match: [quota]
        action: stop
        retry-count: 4
        retry-interval-seconds: 5
oauth-request-scoped-errors:
  codex:
    - status: 503
      match: [busy]
      action: stop-and-cooldown
      retry-count: 6
      retry-interval-seconds: 7
`)
	cfg, err := ParseConfigBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := yaml.Marshal(cfg.CloneForRuntime())
	if err != nil {
		t.Fatal(err)
	}
	roundTrip, err := ParseConfigBytes(encoded)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct {
		rule            RequestScopedErrorRule
		count, interval int
	}{
		{roundTrip.CodexKey[0].RequestScopedErrors[0], 2, 3},
		{roundTrip.VertexCompatAPIKey[0].RequestScopedErrors[0], 4, 5},
		{roundTrip.OAuthRequestScopedErrors["codex"][0], 6, 7},
	} {
		if entry.rule.RetryCount != entry.count || entry.rule.RetryIntervalSeconds != entry.interval {
			t.Fatalf("retry settings lost: %+v", entry)
		}
	}
}
