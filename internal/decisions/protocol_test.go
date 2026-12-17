package decisions

import "testing"

func TestEndpoint(t *testing.T) {
	for _, tt := range []struct{ protocol, base, want string }{
		{OpenAI, "", "https://api.openai.com/v1/decisions"},
		{TypeSafe, "", "https://api.typesafe.ai/v1/systemone"},
		{" TypeSafe ", "http://localhost:9000", "http://localhost:9000/v1/systemone"},
		{OpenAI, "http://localhost:9000/", "http://localhost:9000/v1/decisions"},
		{OpenAI, "https://gateway.example/tenant%2Froute/v1?token=abc/", "https://gateway.example/tenant%2Froute/v1/decisions?token=abc/"},
		{TypeSafe, "https://gateway.example/custom/v1/?tenant=local", "https://gateway.example/custom/v1/systemone?tenant=local"},
		{OpenAI, "https://gateway.example/custom/decisions/", "https://gateway.example/custom/decisions"},
		{Gemini, "", "https://generativelanguage.googleapis.com/v1beta/decisions"},
		{Gemini, "https://aiplatform.googleapis.com/v1beta1/projects/test/locations/global", "https://aiplatform.googleapis.com/v1beta1/projects/test/locations/global/decisions"},
		{Gemini, "http://localhost:9000/cloud/decisions?key=test", "http://localhost:9000/cloud/decisions?key=test"},
	} {
		t.Run(tt.protocol+tt.base, func(t *testing.T) {
			got, errEndpoint := Endpoint(tt.base, tt.protocol)
			if errEndpoint != nil || got != tt.want {
				t.Fatalf("Endpoint() = %q, %v; want %q", got, errEndpoint, tt.want)
			}
		})
	}
	for _, base := range []string{"/relative", "http://:80", "ftp://example.com", "https://user:password@example.com", "https://example.com/#fragment"} {
		if _, errEndpoint := Endpoint(base, OpenAI); errEndpoint == nil {
			t.Errorf("accepted invalid base URL %q", base)
		}
	}
}

func TestValidateRequest(t *testing.T) {
	for _, tt := range []struct {
		protocol, body string
		valid          bool
	}{
		{OpenAI, `{"model":"decision-model","input":"text","questions":[{"name":"q","type":"predicate"}]}`, true},
		{TypeSafe, `{"model":"jev","state":{"ticket":"text"},"questions":{"q":{"type":"noul"}},"assets":{},"stream":false}`, true},
		{Gemini, `{"model":"gemini-decision-2","input":[{"type":"text","text":"text"}],"questions":{"q":{"type":"score","criteria":["low","high"]}}}`, true},
		{OpenAI, `{"model":"m","input":"text","questions":{"q":{"type":"predicate"}}}`, false},
		{TypeSafe, `{"model":"m","input":"text","questions":{"q":{"type":"noul"}}}`, false},
		{Gemini, `{"model":"m","input":"text","questions":{"q":{"type":"box"}}}`, false},
		{OpenAI, `{"model":"m","input":"text","questions":[{"type":"predicate"}],"stream":true}`, false},
		{OpenAI, `{"model":"m","input":"text","questions":[{"type":"predicate"}],"stream":"false"}`, false},
		{OpenAI, `{"model":" ","input":"text","questions":[{"type":"predicate"}]}`, false},
		{Gemini, `{"model":"m","input":"text","questions":{}}`, false},
		{OpenAI, `[]`, false},
	} {
		_, errValidate := ValidateRequest([]byte(tt.body), tt.protocol)
		if (errValidate == nil) != tt.valid {
			t.Errorf("%s: validation error = %v, valid=%v; body=%s", tt.protocol, errValidate, tt.valid, tt.body)
		}
	}
}
