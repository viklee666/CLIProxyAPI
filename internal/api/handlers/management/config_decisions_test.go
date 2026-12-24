package management

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func TestDecisionsManagementCRUD(t *testing.T) {
	h := &Handler{cfg: &config.Config{}, configFilePath: writeTestConfigFile(t)}
	call := func(method, path, body string, handler gin.HandlerFunc) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(method, path, strings.NewReader(body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		handler(ctx)
		return rec
	}
	for _, protocol := range []string{"openai", "typesafe", "gemini"} {
		rec := call(http.MethodPost, "/decisions-api-key", `{"protocol":"`+protocol+`","api-key":"same-key","base-url":"http://localhost:9100/v1","models":[{"name":"native","alias":"public"}]}`, h.PostDecisionsKey)
		if rec.Code != http.StatusOK {
			t.Fatalf("create %s: %d %s", protocol, rec.Code, rec.Body.String())
		}
	}
	list := call(http.MethodGet, "/decisions-api-key?limit=2", "", h.GetDecisionsKeys)
	if list.Code != http.StatusOK {
		t.Fatal(list.Body.String())
	}
	indices := decisionsConfigAuthIndices(h.cfg.DecisionsKey, nil)
	if indices[0] == "" || indices[0] == indices[1] || indices[1] == indices[2] {
		t.Fatalf("protocol indices collided: %v", indices)
	}
	patch := call(http.MethodPatch, "/decisions-api-key", `{"match":"same-key","value":{"name":"ambiguous"}}`, h.PatchDecisionsKey)
	if patch.Code != http.StatusBadRequest {
		t.Fatalf("ambiguous patch status=%d", patch.Code)
	}
	patch = call(http.MethodPatch, "/decisions-api-key", `{"match-auth-index":"`+indices[1]+`","value":{"name":"Jev","excluded-models":["*"],"priority":5}}`, h.PatchDecisionsKey)
	if patch.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", patch.Code, patch.Body.String())
	}
	if h.cfg.DecisionsKey[1].Name != "Jev" || h.cfg.DecisionsKey[0].Name != "" || h.cfg.DecisionsKey[1].Models[0].Alias != "public" || h.cfg.DecisionsKey[1].ExcludedModels[0] != "*" {
		t.Fatal("patch modified the wrong protocol or dropped models")
	}
	patch = call(http.MethodPatch, "/decisions-api-key", `{"index":1,"value":{"protocol":"unsupported"}}`, h.PatchDecisionsKey)
	if patch.Code != http.StatusBadRequest || h.cfg.DecisionsKey[1].Protocol != "typesafe" {
		t.Fatal("invalid patch was not atomic")
	}
	data, errRead := os.ReadFile(h.configFilePath)
	if errRead != nil {
		t.Fatal(errRead)
	}
	parsed, errParse := config.ParseConfigBytes(data)
	if errParse != nil || len(parsed.DecisionsKey) != 3 || parsed.DecisionsKey[1].Name != "Jev" {
		t.Fatalf("persisted config=%+v, error=%v", parsed, errParse)
	}
	removed := call(http.MethodDelete, "/decisions-api-key?auth-index="+indices[1], "", h.DeleteDecisionsKey)
	if removed.Code != http.StatusOK || len(h.cfg.DecisionsKey) != 2 || h.cfg.DecisionsKey[1].Protocol != "gemini" {
		t.Fatalf("delete: %d %s", removed.Code, removed.Body.String())
	}
	body, errEncode := json.Marshal(map[string]any{"items": h.cfg.DecisionsKey})
	if errEncode != nil {
		t.Fatal(errEncode)
	}
	put := call(http.MethodPut, "/decisions-api-key", string(body), h.PutDecisionsKeys)
	if put.Code != http.StatusOK {
		t.Fatalf("put: %d %s", put.Code, put.Body.String())
	}
	list = call(http.MethodGet, "/decisions-api-key", "", h.GetDecisionsKeys)
	if ojson.GetBytes(list.Body.Bytes(), "decisions-api-key.#").Int() != 2 {
		t.Fatalf("list: %s", list.Body.String())
	}
}
