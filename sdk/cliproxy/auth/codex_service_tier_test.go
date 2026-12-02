package auth

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/clientaccess"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/registry"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

type serviceTierProbeExecutor struct{ mockCustomErrorExecutor }

func (e *serviceTierProbeExecutor) ExecuteStream(ctx context.Context, auth *Auth, req cliproxyexecutor.Request, opts cliproxyexecutor.Options) (*cliproxyexecutor.StreamResult, error) {
	if _, err := e.Execute(ctx, auth, req, opts); err != nil {
		return nil, err
	}
	chunks := make(chan cliproxyexecutor.StreamChunk, 1)
	chunks <- cliproxyexecutor.StreamChunk{Payload: []byte(`{"ok":true}`)}
	close(chunks)
	return &cliproxyexecutor.StreamResult{Chunks: chunks}, nil
}

func TestManagerCodexServiceTierGroupContext(t *testing.T) {
	ctx := context.Background()
	service, err := clientaccess.New(filepath.Join(t.TempDir(), "groups.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Error(err)
		}
	})
	group, err := service.CreateGroup(ctx, clientaccess.GroupCreate{Name: "fast", ForceFast: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.ReplaceCredentialBindings(ctx, clientaccess.CredentialBindingBatch{AuthIndices: []string{"tier-index"}, Groups: []clientaccess.CredentialGroupInput{{GroupID: group.ID}}}); err != nil {
		t.Fatal(err)
	}
	manager := NewManager(nil, &RoundRobinSelector{}, nil)
	manager.SetCredentialGroupResolver(service)
	auth := &Auth{ID: "tier-context", Index: "tier-index", Provider: "codex", Status: StatusActive}
	if _, err := manager.Register(ctx, auth); err != nil {
		t.Fatal(err)
	}
	registry.GetGlobalRegistry().RegisterClient(auth.ID, auth.Provider, []*registry.ModelInfo{{ID: "tier-model"}})
	t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(auth.ID) })
	want := "priority"
	calls := 0
	exec := &serviceTierProbeExecutor{mockCustomErrorExecutor{identifier: "codex", executeFn: func(ctx context.Context, a *Auth, _ cliproxyexecutor.Request, _ cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
		calls++
		if got := cliproxyexecutor.CodexGroupServiceTier(ctx, a.Index); got != want {
			t.Errorf("group tier=%q, want %q", got, want)
		}
		return cliproxyexecutor.Response{Payload: []byte(`{"ok":true}`)}, nil
	}}}
	manager.RegisterExecutor(exec)
	req := cliproxyexecutor.Request{Model: "tier-model", Payload: []byte(`{"input":[]}`)}
	for _, opts := range []cliproxyexecutor.Options{{}, clientGroupOptions("1", false)} {
		if _, err := manager.Execute(ctx, []string{"codex"}, req, opts); err != nil {
			t.Fatal(err)
		}
		stream, err := manager.ExecuteStream(ctx, []string{"codex"}, req, opts)
		if err != nil {
			t.Fatal(err)
		}
		for chunk := range stream.Chunks {
			if chunk.Err != nil {
				t.Fatal(chunk.Err)
			}
		}
	}
	on := true
	if _, err := service.UpdateGroup(ctx, group.ID, clientaccess.GroupUpdate{ForceUltrafast: &on}); err != nil {
		t.Fatal(err)
	}
	want = "ultrafast"
	if _, err := manager.Execute(ctx, []string{"codex"}, req, cliproxyexecutor.Options{}); err != nil {
		t.Fatal(err)
	}
	if calls != 5 {
		t.Fatalf("calls=%d", calls)
	}
}
