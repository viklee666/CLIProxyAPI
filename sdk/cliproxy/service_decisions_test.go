package cliproxy

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/decisions"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/watcher/synthesizer"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/api/handlers"
	decisionhandlers "github.com/router-for-me/CLIProxyAPI/v7/sdk/api/handlers/decisions"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/api/handlers/openai"
	coreauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
	"github.com/tidwall/gjson"
)

func TestDecisionsNativeProtocolsLocalUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		body, errRead := io.ReadAll(r.Body)
		if errRead != nil {
			t.Error(errRead)
			w.WriteHeader(500)
			return
		}
		protocol := r.URL.Query().Get("protocol")
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-Local-Header") != protocol {
			t.Errorf("invalid upstream request: %s %s, headers=%v", r.Method, r.URL, r.Header)
		}
		if model := gjson.GetBytes(body, "model").String(); model != "native-"+protocol {
			t.Errorf("wrong model alias resolution: got %s for %s", model, protocol)
		}
		if r.Header.Get("Authorization") != "Bearer local-"+protocol {
			t.Errorf("wrong credential for %s: %v", protocol, r.Header)
		}
		if r.Header.Get("X-Goog-Api-Key") != "" {
			t.Error("unexpected API key header in Bearer request")
		}
		if gjson.GetBytes(body, "vendor.keep").String() != "yes" {
			t.Error("vendor field was dropped")
		}
		if protocol == decisions.TypeSafe {
			if r.URL.Path != "/gateway/v1/systemone" || gjson.GetBytes(body, "stream").Exists() {
				t.Errorf("incorrect System One endpoint or stream field: %s %s", r.URL.Path, body)
			}
			if strings.Index(string(body), `"z_first"`) > strings.Index(string(body), `"a_second"`) || strings.Index(string(body), `"z_option"`) > strings.Index(string(body), `"a_option"`) {
				t.Errorf("System One JSON member order was changed: %s", body)
			}
		} else if protocol == decisions.Gemini {
			if r.URL.Path != "/v1beta1/projects/local/locations/global/decisions" {
				t.Errorf("wrong Google Cloud URL: %s", r.URL.Path)
			}
		} else if r.URL.Path != "/gateway/v1/decisions" {
			t.Errorf("wrong OpenAI URL: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "decisions-local")
		fmt.Fprintf(w, `{"model":"resolved-%s","answers":{"result":{"type":"noul","noul":0.9}},"usage":{"input_tokens":17,"output_tokens":2},"vendor_response":true}`, protocol)
	}))
	t.Cleanup(upstream.Close)
	cfg := &config.Config{SDKConfig: config.SDKConfig{PassthroughHeaders: true}}
	for _, protocol := range []string{decisions.OpenAI, decisions.TypeSafe, decisions.Gemini} {
		base := upstream.URL + "/gateway/v1"
		if protocol == decisions.Gemini {
			base = upstream.URL + "/v1beta1/projects/local/locations/global/decisions"
		}
		cfg.DecisionsKey = append(cfg.DecisionsKey, config.DecisionsKey{
			Protocol: protocol, AuthType: "bearer",
			GeminiKey: config.GeminiKey{APIKey: "local-" + protocol, BaseURL: base + "?protocol=" + protocol, Headers: map[string]string{"X-Local-Header": protocol}, Models: []config.GeminiModel{{Name: "native-" + protocol, Alias: "decisions-local-shared"}}},
		})
	}
	if errNormalize := cfg.NormalizeDecisionsKeys(); errNormalize != nil {
		t.Fatal(errNormalize)
	}
	manager := coreauth.NewManager(nil, nil, nil)
	manager.SetConfig(cfg)
	service := &Service{cfg: cfg, coreManager: manager}
	auths, errSynthesize := synthesizer.NewConfigSynthesizer().Synthesize(&synthesizer.SynthesisContext{Config: cfg, Now: time.Now(), IDGenerator: synthesizer.NewStableIDGenerator()})
	if errSynthesize != nil {
		t.Fatal(errSynthesize)
	}
	if len(auths) != 3 {
		t.Fatalf("got %d credentials", len(auths))
	}
	for _, auth := range auths {
		service.registerExecutorForAuth(auth, false)
		if _, errRegister := manager.Register(context.Background(), auth); errRegister != nil {
			t.Fatal(errRegister)
		}
		service.registerModelsForAuth(context.Background(), auth)
		t.Cleanup(func() { GlobalModelRegistry().UnregisterClient(auth.ID) })
		models := GlobalModelRegistry().GetModelsForClient(auth.ID)
		if len(models) != 1 || models[0].ID != "decisions-local-shared" || models[0].Type != "decisions" {
			t.Fatalf("unexpected Decisions catalog: %+v", models)
		}
	}
	baseHandler := handlers.NewBaseAPIHandlers(&cfg.SDKConfig, manager)
	router := gin.New()
	for protocol, path := range map[string]string{decisions.OpenAI: "/v1/decisions", decisions.TypeSafe: "/v1/systemone", decisions.Gemini: "/v1beta1/decisions"} {
		router.POST(path, decisionhandlers.NewAPIHandler(baseHandler, protocol).Decisions)
	}
	router.POST("/v1/chat/completions", openai.NewOpenAIAPIHandler(baseHandler).ChatCompletions)
	for _, tt := range []struct{ protocol, path, body string }{
		{decisions.OpenAI, "/v1/decisions", `{"model":"decisions-local-shared","input":"ready","questions":[{"name":"ready","type":"predicate","instructions":"Ready?"}],"vendor":{"keep":"yes"}}`},
		{decisions.TypeSafe, "/v1/systemone", `{"model":"decisions-local-shared","state":{"z_first":1,"a_second":2},"questions":{"z_first":{"type":"choice","criteria":{"z_option":"Z","a_option":"A"}},"a_second":{"type":"noul"}},"stream":false,"vendor":{"keep":"yes"}}`},
		{decisions.Gemini, "/v1beta1/decisions", `{"model":"decisions-local-shared","input":"ready","questions":{"ready":{"type":"noul","instructions":"Ready?"}},"vendor":{"keep":"yes"}}`},
	} {
		t.Run(tt.protocol, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer downstream-secret")
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d: %s", rec.Code, rec.Body.String())
			}
			if !gjson.GetBytes(rec.Body.Bytes(), "vendor_response").Bool() || gjson.GetBytes(rec.Body.Bytes(), "model").String() != "resolved-"+tt.protocol {
				t.Fatalf("vendor response changed: %s", rec.Body.String())
			}
			if rec.Header().Get("X-Request-Id") != "decisions-local" {
				t.Fatalf("response header lost: %v", rec.Header())
			}
		})
	}
	before := calls.Load()
	for _, body := range []string{`{"model":"decisions-local-shared","messages":[{"role":"user","content":"ready"}]}`, `{"model":"decisions-local-shared","input":"ready","questions":[{"type":"predicate"}],"stream":true}`} {
		path := "/v1/chat/completions"
		if strings.Contains(body, "questions") {
			path = "/v1/decisions"
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
		if rec.Code == http.StatusOK {
			t.Errorf("accepted incompatible request: %s", rec.Body.String())
		}
	}
	if calls.Load() != before {
		t.Error("incompatible request reached Decisions upstream")
	}
}
