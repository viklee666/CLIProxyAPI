package executor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/decisions"
	coreauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	coreexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/usage"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/translator"
)

type decisionsUsageCapture struct{ records chan usage.Record }

func (p *decisionsUsageCapture) HandleUsage(_ context.Context, record usage.Record) {
	if record.Model == "decisions-usage-local" {
		select {
		case p.records <- record:
		default:
		}
	}
}

func TestDecisionsExecutorUsage(t *testing.T) {
	capture := &decisionsUsageCapture{records: make(chan usage.Record, 8)}
	usage.RegisterNamedPlugin(t.Name(), capture)
	t.Cleanup(func() { usage.UnregisterNamedPlugin(t.Name()) })
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"answers":{},"usage":{"input_tokens":17,"output_tokens":2}}`))
	}))
	defer upstream.Close()
	for _, protocol := range []string{decisions.OpenAI, decisions.TypeSafe, decisions.Gemini} {
		t.Run(protocol, func(t *testing.T) {
			body := `{"model":"decisions-usage-local","input":"ready","questions":{"q":{"type":"noul"}}}`
			if protocol == decisions.OpenAI {
				body = `{"model":"decisions-usage-local","input":"ready","questions":[{"name":"q","type":"predicate"}]}`
			} else if protocol == decisions.TypeSafe {
				body = `{"model":"decisions-usage-local","state":"ready","questions":{"q":{"type":"noul"}}}`
			}
			auth := &coreauth.Auth{ID: "usage-" + protocol, Provider: decisions.Provider(protocol), Attributes: map[string]string{"api_key": "local-key", "base_url": upstream.URL}}
			_, errExecute := NewDecisionsExecutor(&config.Config{}, protocol).Execute(context.Background(), auth, coreexecutor.Request{Model: "decisions-usage-local", Payload: []byte(body)}, coreexecutor.Options{SourceFormat: translator.FromString(decisions.Format(protocol))})
			if errExecute != nil {
				t.Fatal(errExecute)
			}
			select {
			case record := <-capture.records:
				if record.Provider != decisions.Provider(protocol) || record.Failed || record.Detail.InputTokens != 17 || record.Detail.OutputTokens != 2 || record.Detail.TotalTokens != 19 || record.AuthID != auth.ID {
					t.Errorf("incorrect usage: %+v", record)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("usage was not published")
			}
		})
	}
}

func TestDecisionsExecutorGeminiGatewayAuth(t *testing.T) {
	for _, body := range []string{
		`{"answers":{"q":{"noul":0.8}},"usage_metadata":{"promptTokenCount":10,"candidatesTokenCount":0,"totalTokenCount":10}}`,
		`{"prompt_feedback":{"block_reason":"SAFETY"},"usage":{"input_tokens":10,"output_tokens":0}}`,
	} {
		t.Run(body, func(t *testing.T) {
			testDecisionsGeminiResponse(t, body)
		})
	}
}

func testDecisionsGeminiResponse(t *testing.T, body string) {
	t.Helper()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "local-key" || r.Header.Get("Authorization") != "" {
			t.Errorf("wrong Gemini gateway authentication: %v", r.Header)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer upstream.Close()
	auth := &coreauth.Auth{ID: "local-gemini", Provider: decisions.Provider(decisions.Gemini), Attributes: map[string]string{"base_url": upstream.URL, "api_key": "local-key", "decisions_auth_type": "api-key"}}
	exec := NewDecisionsExecutor(&config.Config{}, decisions.Gemini)
	resp, errExecute := exec.Execute(context.Background(), auth, coreexecutor.Request{Model: "gemini-decision-2", Payload: []byte(`{"model":"gemini-decision-2","input":"ready","questions":{"q":{"type":"noul"}}}`)}, coreexecutor.Options{SourceFormat: translator.FormatDecisionsGemini})
	if errExecute != nil || string(resp.Payload) != body {
		t.Fatalf("Execute() = %+v, %v", resp, errExecute)
	}
}

func TestDecisionsExecutorUpstreamErrors(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
		want   int
	}{
		{"rate_limit", 429, `{"error":{"message":"busy"}}`, 429},
		{"invalid_key", 401, `{"error":{"message":"invalid key"}}`, 401},
		{"invalid_json", 200, `<html>gateway error</html>`, 502},
		{"chat_response", 200, `{"choices":[]}`, 502},
	} {
		t.Run(tt.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer upstream.Close()
			auth := &coreauth.Auth{ID: "local-error", Provider: "decisions-openai", Attributes: map[string]string{"api_key": "local-key", "base_url": upstream.URL}}
			_, errExecute := NewDecisionsExecutor(&config.Config{}, decisions.OpenAI).Execute(context.Background(), auth, coreexecutor.Request{Model: "m", Payload: []byte(`{"model":"m","input":"ready","questions":[{"name":"q","type":"predicate"}]}`)}, coreexecutor.Options{SourceFormat: translator.FormatDecisionsOpenAI})
			status, ok := errExecute.(interface{ StatusCode() int })
			if !ok || status.StatusCode() != tt.want {
				t.Fatalf("error=%v, want HTTP %d", errExecute, tt.want)
			}
			if tt.status != http.StatusOK && !strings.Contains(errExecute.Error(), tt.body) {
				t.Errorf("upstream error was lost: %v", errExecute)
			}
		})
	}
}
