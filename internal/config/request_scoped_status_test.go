package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRequestScopedStatusOnlyConfigRoundTrip(t *testing.T) {
	rule := RequestScopedErrorRule{Status: 401, Action: "stop", RetryCount: 5, RetryIntervalSeconds: 1}
	cfg := &Config{
		CodexKey:                 []CodexKey{{APIKey: "key", BaseURL: "https://example.test", RequestScopedErrors: []RequestScopedErrorRule{rule}}},
		OAuthRequestScopedErrors: map[string][]RequestScopedErrorRule{"codex": {rule}},
	}
	for round := 0; round < 2; round++ {
		encoded, errMarshal := yaml.Marshal(cfg.CloneForRuntime())
		if errMarshal != nil {
			t.Fatal(errMarshal)
		}
		parsed, errParse := ParseConfigBytes(encoded)
		if errParse != nil {
			t.Fatal(errParse)
		}
		for source, rules := range map[string][]RequestScopedErrorRule{
			"provider": parsed.CodexKey[0].RequestScopedErrors,
			"oauth":    parsed.OAuthRequestScopedErrors["codex"],
		} {
			if len(rules) != 1 {
				t.Fatalf("%s rules lost on round trip %d: %+v", source, round, rules)
			}
			got := rules[0]
			if got.Status != 401 || got.Action != "stop" || got.RetryCount != 5 || got.RetryIntervalSeconds != 1 || len(got.Match) != 0 || len(got.MatchRegexr) != 0 {
				t.Fatalf("%s status-only rule changed: %+v", source, got)
			}
		}
		cfg = parsed
	}
}
