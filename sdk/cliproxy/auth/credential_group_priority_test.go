package auth

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/clientaccess"
	internalconfig "github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/registry"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

// Use the persisted resolver: a mock that only supplies explicit priorities
// misses the default binding value that used to flatten every priority tier.
func TestManagerDefaultGroupPriorityPreservesCredentialPriority(t *testing.T) {
	ctx := context.Background()
	service, errNew := clientaccess.New(filepath.Join(t.TempDir(), "client-access.sqlite"))
	if errNew != nil {
		t.Fatal(errNew)
	}
	t.Cleanup(func() {
		if errClose := service.Close(); errClose != nil {
			t.Error(errClose)
		}
	})
	group, errGroup := service.CreateGroup(ctx, clientaccess.GroupCreate{Name: "routing"})
	if errGroup != nil {
		t.Fatal(errGroup)
	}
	if errBindings := service.ReplaceCredentialBindings(ctx, clientaccess.CredentialBindingBatch{
		AuthIndices: []string{"group-high", "group-low"},
		Groups:      []clientaccess.CredentialGroupInput{{GroupID: group.ID}},
	}); errBindings != nil {
		t.Fatal(errBindings)
	}

	strategies := map[string]func() Selector{
		"round-robin":          func() Selector { return &RoundRobinSelector{} },
		"weighted-round-robin": func() Selector { return &WeightedRoundRobinSelector{} },
		"fill-first":           func() Selector { return &FillFirstSelector{} },
		"adaptive": func() Selector {
			return NewAdaptiveSelector(internalconfig.AdaptiveRoutingConfig{
				TopK: 1, Weights: internalconfig.AdaptiveRoutingWeights{Load: 1},
			})
		},
	}
	for strategy, newSelector := range strategies {
		for _, path := range []string{"single", "mixed", "cross-provider"} {
			for _, highKind := range []string{"apikey", "oauth"} {
				for _, caller := range []string{"group", "all-groups", "admin"} {
					for _, sticky := range []bool{false, true} {
						t.Run(fmt.Sprintf("%s/%s/%s/%s/sticky=%t", strategy, path, highKind, caller, sticky), func(t *testing.T) {
							selector := newSelector()
							high := &Auth{
								ID: t.Name() + "-z-high", Index: "group-high", Provider: "codex", Status: StatusActive,
								Attributes: map[string]string{"priority": "4", "api_key": "test-key"},
								Metadata:   map[string]any{"concurrency_limit": 3},
							}
							low := &Auth{
								ID: t.Name() + "-a-low", Index: "group-low", Provider: "codex", Status: StatusActive,
								Attributes: map[string]string{"priority": "2", "auth_kind": "oauth", AttributeSourceBackend: AuthSourceFile},
								Metadata:   map[string]any{"access_token": "test-token"},
							}
							if highKind == "oauth" {
								high.Attributes, low.Attributes = low.Attributes, high.Attributes
								high.Attributes["priority"], low.Attributes["priority"] = "4", "2"
								high.Metadata["access_token"] = "test-token"
								delete(low.Metadata, "access_token")
							}
							providers := []string{"codex"}
							if path == "cross-provider" {
								low.Provider = "group-compatible"
								providers = append(providers, low.Provider)
							}
							if adaptive, ok := selector.(*AdaptiveSelector); ok {
								// Give the lower tier a better load score. Priority must still win.
								t.Cleanup(adaptive.BeginAttempt(high.ID))
							}
							if sticky {
								affinity := NewSessionAffinitySelector(selector)
								t.Cleanup(affinity.Stop)
								selector = affinity
							}
							manager := NewManager(nil, selector, nil)
							manager.SetCredentialGroupResolver(service)
							for _, provider := range providers {
								manager.RegisterExecutor(schedulerTestExecutor{provider: provider})
							}
							const model = "gpt-6-astra"
							for _, candidate := range []*Auth{low, high} {
								registry.GetGlobalRegistry().RegisterClient(candidate.ID, candidate.Provider, []*registry.ModelInfo{{ID: model}})
								t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(candidate.ID) })
								if _, errRegister := manager.Register(WithSkipPersist(ctx), candidate); errRegister != nil {
									t.Fatal(errRegister)
								}
							}
							manager.requestLimiter.states = map[string]*requestLimitState{"auth:" + high.ID: {active: 1}}
							for request := range 4 {
								opts := cliproxyexecutor.Options{Metadata: map[string]any{}}
								if caller != "admin" {
									opts = clientGroupOptions(fmt.Sprint(group.ID), false)
									opts.Metadata[cliproxyexecutor.ClientAllowAllGroupsMetadataKey] = caller == "all-groups"
								}
								if sticky {
									opts.Metadata[cliproxyexecutor.DerivedSessionIDMetadataKey] = fmt.Sprintf("new-session-%d", request)
								}
								var selected *Auth
								var errPick error
								if path == "single" {
									selected, errPick = manager.SelectAuth(ctx, "codex", model, opts)
								} else {
									selected, _, _, errPick = manager.pickNextMixed(ctx, providers, model, opts, nil)
								}
								if errPick != nil || selected == nil || selected.ID != high.ID || authPriority(selected) != 4 {
									t.Fatalf("request %d: selected=%v err=%v, want higher credential with priority 4", request, selected, errPick)
								}
							}
						})
					}
				}
			}
		}
	}
}
