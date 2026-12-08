package auth

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/clientaccess"
	internalconfig "github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/registry"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

func TestSessionAffinityNewHigherPriorityCredentialDoesNotStealSession(t *testing.T) {
	ctx := WithSkipPersist(context.Background())
	access, err := clientaccess.New(filepath.Join(t.TempDir(), "access.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if errClose := access.Close(); errClose != nil {
			t.Error(errClose)
		}
	})
	group, err := access.CreateGroup(ctx, clientaccess.GroupCreate{Name: "sticky"})
	if err != nil {
		t.Fatal(err)
	}
	if errBindings := access.ReplaceCredentialBindings(ctx, clientaccess.CredentialBindingBatch{AuthIndices: []string{"sticky-low", "sticky-high"}, Groups: []clientaccess.CredentialGroupInput{{GroupID: group.ID}}}); errBindings != nil {
		t.Fatal(errBindings)
	}
	strategies := map[string]func() Selector{
		"round-robin": func() Selector { return &RoundRobinSelector{} },
		"fill-first":  func() Selector { return &FillFirstSelector{} },
		"weighted":    func() Selector { return &WeightedRoundRobinSelector{} },
		"adaptive":    func() Selector { return NewAdaptiveSelector(internalconfig.AdaptiveRoutingConfig{}) },
	}
	for strategy, newSelector := range strategies {
		for _, kind := range []string{"apikey", "oauth"} {
			for _, caller := range []string{"admin", "group"} {
				for _, change := range []string{"add", "enable"} {
					t.Run(fmt.Sprintf("%s/%s/%s/%s", strategy, kind, caller, change), func(t *testing.T) {
						affinity := NewSessionAffinitySelector(newSelector())
						defer affinity.Stop()
						m := NewManager(nil, affinity, nil)
						m.SetCredentialGroupResolver(access)
						low := &Auth{ID: t.Name() + "-low", Index: "sticky-low", Provider: "codex", Status: StatusActive, Attributes: map[string]string{"priority": "1", "api_key": "test"}}
						high := &Auth{ID: t.Name() + "-high", Index: "sticky-high", Provider: "compatible", Status: StatusActive, Attributes: map[string]string{"priority": "100", "api_key": "test"}}
						if kind == "oauth" {
							high.Attributes = map[string]string{"priority": "100", "auth_kind": "oauth", AttributeSourceBackend: AuthSourceFile}
						} else {
							low.Attributes = map[string]string{"priority": "1", "auth_kind": "oauth", AttributeSourceBackend: AuthSourceFile}
						}
						register := func(a *Auth) {
							t.Helper()
							m.RegisterExecutor(schedulerTestExecutor{provider: a.Provider})
							if _, errRegister := m.Register(ctx, a); errRegister != nil {
								t.Fatal(errRegister)
							}
							registry.GetGlobalRegistry().RegisterClient(a.ID, a.Provider, []*registry.ModelInfo{{ID: "shared-model"}})
							t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(a.ID) })
						}
						register(low)
						if change == "enable" {
							high.Disabled = true
							high.Status = StatusDisabled
							register(high)
						}
						pick := func(session string) *Auth {
							t.Helper()
							opts := cliproxyexecutor.Options{Metadata: map[string]any{}}
							if caller == "group" {
								opts = clientGroupOptions(fmt.Sprint(group.ID), false)
							}
							opts.Metadata[cliproxyexecutor.DerivedSessionIDMetadataKey] = session
							a, _, _, errPick := m.pickNextMixed(ctx, []string{low.Provider, high.Provider}, "shared-model", opts, nil)
							if errPick != nil || a == nil {
								t.Fatalf("pick=%v error=%v", a, errPick)
							}
							return a
						}
						if got := pick("existing"); got.ID != low.ID {
							t.Fatal("initial binding was not low credential")
						}
						if change == "enable" {
							high.Disabled = false
							high.Status = StatusActive
							if _, errUpdate := m.Update(ctx, high); errUpdate != nil {
								t.Fatal(errUpdate)
							}
						} else {
							register(high)
						}
						for range 3 {
							if got := pick("existing"); got.ID != low.ID {
								t.Fatal("higher priority stole active session")
							}
						}
						if got := pick("new"); got.ID != high.ID {
							t.Fatal("new session did not use highest priority")
						}
						// Expiration is deterministic and does not wait for a wall-clock TTL.
						affinity.cache.mu.Lock()
						for key, entry := range affinity.cache.entries {
							entry.expiresAt = time.Now().Add(-time.Hour)
							affinity.cache.entries[key] = entry
						}
						for key, entry := range affinity.cache.groups {
							entry.expiresAt = time.Now().Add(-time.Hour)
							affinity.cache.groups[key] = entry
						}
						affinity.cache.mu.Unlock()
						if got := pick("existing"); got.ID != high.ID {
							t.Fatal("expired session did not select highest priority")
						}
						resultOpts := cliproxyexecutor.Options{}
						if caller == "group" {
							resultOpts = clientGroupOptions(fmt.Sprint(group.ID), false)
						}
						failureCtx := newUpstreamAttemptContext(ctx)
						cliproxyexecutor.MarkUpstreamAttempt(failureCtx)
						for range 6 {
							m.MarkResult(failureCtx, Result{AuthID: high.ID, Provider: high.Provider, Model: "shared-model", RouteModel: "shared-model", RegistrationEpoch: high.RegistrationEpoch, Error: &Error{HTTPStatus: 503, Message: "upstream failure"}, Options: resultOpts})
						}
						if got := pick("existing"); got.ID != low.ID {
							t.Fatal("exhausted credential retained session")
						}
					})
				}
			}
		}
	}
}
