package collector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/seakee/cpa-manager-plus/apps/manager-server/internal/usage"
)

func TestEnrichAccountSnapshotsFillsMissingAuthIdentityAndCachesCoverage(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Query().Get("view") != "snapshot" {
			t.Errorf("view = %q, want snapshot", r.URL.Query().Get("view"))
		}
		if got := r.Header.Get("Authorization"); got != "Bearer management-key" {
			t.Errorf("Authorization = %q, want management key", got)
		}
		indices := r.URL.Query()["auth_index"]
		if len(indices) != 1 {
			t.Errorf("auth_index query = %#v, want one index", indices)
			http.Error(w, "invalid auth index", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch indices[0] {
		case "auth-1":
			_, _ = w.Write([]byte(`{"files":[{"auth_index":"auth-1","name":"codex-auth.json","label":"Codex account","provider":"codex","account":"alice@example.com","project_id":"project-1"}]}`))
		case "auth-2":
			_, _ = w.Write([]byte(`{"files":[{"auth_index":"auth-2","name":"custom-auth.json","label":"Custom upstream","provider":"openai-compatibility-acme"}]}`))
		case "missing":
			_, _ = w.Write([]byte(`{"files":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	resolver := newAuthSnapshotResolver()
	manager := &Manager{snapshotResolver: resolver}
	cfg := RuntimeConfig{CPAUpstreamURL: server.URL, ManagementKey: "management-key"}
	events := []usage.Event{{
		AuthIndex:       "auth-1",
		AccountSnapshot: "existing-account",
	}}
	manager.enrichAccountSnapshots(context.Background(), cfg, events)
	if events[0].AccountSnapshot != "existing-account" {
		t.Fatalf("existing account snapshot was overwritten: %q", events[0].AccountSnapshot)
	}
	if events[0].AuthLabelSnapshot != "Codex account" || events[0].AuthFileSnapshot != "codex-auth.json" || events[0].AuthProviderSnapshot != "codex" || events[0].AuthProjectIDSnapshot != "project-1" {
		t.Fatalf("incomplete auth snapshot enrichment: %+v", events[0])
	}
	if events[0].AuthSnapshotAtMS == 0 {
		t.Fatal("auth snapshot capture time was not set")
	}

	second := resolver.lookup(context.Background(), cfg, map[string]struct{}{"auth-2": {}})
	if second["auth-2"].Provider != "openai-compatibility-acme" {
		t.Fatalf("second auth provider snapshot = %#v", second["auth-2"])
	}
	for range 2 {
		if result := resolver.lookup(context.Background(), cfg, map[string]struct{}{"missing": {}}); len(result) != 0 {
			t.Fatalf("missing auth index unexpectedly resolved: %#v", result)
		}
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("snapshot requests = %d, want 3 (new ids fetch once; cached misses do not refetch)", got)
	}
}
