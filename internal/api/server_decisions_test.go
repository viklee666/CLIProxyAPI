package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecisionsRoutesValidateNativeRequests(t *testing.T) {
	server := newTestServer(t)
	for _, path := range []string{
		"/v1/decisions", "/v1/systemone", "/v1beta/decisions", "/v1beta1/decisions",
		"/v1beta1/projects/local/locations/global/decisions", "/v1/projects/local/locations/us/decisions",
	} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":""}`))
			req.Header.Set("Authorization", "Bearer test-key")
			server.engine.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "model must be a non-empty string") {
				t.Fatalf("route status=%d: %s", rec.Code, rec.Body.String())
			}
			rec = httptest.NewRecorder()
			server.engine.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`)))
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("unauthenticated status=%d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}
