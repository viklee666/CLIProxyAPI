package config

import (
	"encoding/json"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestDecisionsConfigRoundTrip(t *testing.T) {
	cfg, errParse := ParseConfigBytes([]byte(`decisions-api-key:
  - protocol: " OpenAI "
    api-key: " local-key "
    base-url: "http://localhost:9100/proxy/v1/"
    models:
      - name: decision-native
        alias: decision-public
  - protocol: typesafe
    api-key: local-key
    base-url: http://localhost:9100/proxy/v1/
  - protocol: gemini
    api-key: local-token
    auth-type: bearer
    base-url: http://localhost:9100/v1beta1/projects/local/locations/global
`))
	if errParse != nil {
		t.Fatal(errParse)
	}
	if len(cfg.DecisionsKey) != 3 {
		t.Fatalf("got %d credentials", len(cfg.DecisionsKey))
	}
	entry := cfg.DecisionsKey[0]
	if entry.Protocol != "openai" || entry.APIKey != "local-key" || entry.Models[0].Alias != "decision-public" {
		t.Fatalf("unexpected normalization: %+v", entry)
	}
	for _, encode := range []func(any) ([]byte, error){json.Marshal, yaml.Marshal} {
		data, errEncode := encode(map[string]any{"decisions-api-key": cfg.DecisionsKey})
		if errEncode != nil {
			t.Fatal(errEncode)
		}
		parsed, errDecode := ParseConfigBytes(data)
		if errDecode != nil {
			t.Fatal(errDecode)
		}
		if len(parsed.DecisionsKey) != 3 || parsed.DecisionsKey[2].AuthType != "bearer" || parsed.DecisionsKey[0].Models[0].Name != "decision-native" {
			t.Fatalf("lost Decisions configuration in round trip")
		}
	}
}

func TestDecisionsConfigRejectsInvalidEntries(t *testing.T) {
	for _, body := range []string{
		"protocol: chat\n    api-key: key",
		"protocol: openai\n    api-key: ''",
		"protocol: typesafe\n    api-key: key\n    base-url: ftp://example.com",
		"protocol: openai\n    api-key: key\n    auth-type: api-key",
		"protocol: typesafe\n    api-key: key\n    rpm-limit: -1",
		"protocol: openai\n    api-key: key\n    weight: 1000001",
	} {
		_, errParse := ParseConfigBytes([]byte("decisions-api-key:\n  - " + body + "\n"))
		if errParse == nil {
			t.Errorf("accepted invalid entry: %s", body)
		}
	}
	cfg, errParse := ParseConfigBytes([]byte("decisions-api-key:\n  - protocol: openai\n    api-key: key\n  - protocol: openai\n    api-key: key\n"))
	if errParse != nil || len(cfg.DecisionsKey) != 1 {
		t.Fatalf("deduplication = %+v, %v", cfg, errParse)
	}
	if strings.Contains(cfg.DecisionsKey[0].Provider(), "typesafe") {
		t.Fatal("wrong protocol provider")
	}
}
