package gemini

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/api/handlers"
)

func TestGeminiModelEndpointsReturnVertexPrefixedModels(t *testing.T) {
	gin.SetMode(gin.TestMode)
	clientID := t.Name() + "-vertex-gcp"
	registry.GetGlobalRegistry().RegisterClient(clientID, "vertex", []*registry.ModelInfo{
		{ID: "gemini-4-argon", Name: "models/gemini-4-argon", DisplayName: "Gemini 4 Argon"},
		{ID: "gcp/gemini-4-argon", Name: "models/gcp/gemini-4-argon", DisplayName: "Gemini 4 Argon", MetadataModelID: "gemini-4-argon"},
	})
	t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(clientID) })

	handler := NewGeminiAPIHandler(&handlers.BaseAPIHandler{})
	router := gin.New()
	router.GET("/v1beta/models", handler.GeminiModels)
	router.GET("/v1beta/models/*action", handler.GeminiGetHandler)

	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, httptest.NewRequest(http.MethodGet, "/v1beta/models", nil))
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /v1beta/models status = %d, want 200", listRec.Code)
	}
	if !strings.Contains(listRec.Body.String(), `"name":"models/gcp/gemini-4-argon"`) {
		t.Fatalf("model list omitted prefixed Vertex model: %s", listRec.Body.String())
	}

	for _, path := range []string{
		"/v1beta/models/gcp/gemini-4-argon",
		"/v1beta/models/gemini-4-argon",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200 (body: %s)", path, rec.Code, rec.Body.String())
		}
	}
}
