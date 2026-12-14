package auth

import (
	"bytes"
	"context"
	"testing"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

func TestTurnGuardSelectedProviderOnly(t *testing.T) {
	body := []byte(`{"messages":[{"role":"user","content":"start"},{"role":"assistant","content":"one"},{"role":"user","content":"next"},{"role":"assistant","content":"two"}]}`)
	req := executor.Request{Model: "same-model", Payload: body}
	enabled := &Auth{Provider: "custom", Metadata: map[string]any{"turn_guard": map[string]any{"enabled": true, "max-turns": 2, "keep-recent-turns": 1}}}
	for _, stream := range []bool{false, true} {
		for _, tc := range []struct {
			auth *Auth
			alt  string
			want bool
		}{{enabled, "", true}, {&Auth{Provider: "custom"}, "", false}, {enabled, "responses/compact", false}} {
			opts := executor.Options{Stream: stream, Alt: tc.alt, OriginalRequest: body, SourceFormat: "openai"}
			got, updated, err := applyRequestAfterAuthInterceptor(context.Background(), nil, "custom", tc.auth, req, opts, req.Model)
			if err != nil || !bytes.Equal(got.Payload, updated.OriginalRequest) || bytes.Contains(got.Payload, []byte("turn-guard-checkpoint")) != tc.want || (!tc.want && !bytes.Equal(got.Payload, body)) {
				t.Fatalf("stream=%v want=%v err=%v payload=%s", stream, tc.want, err, got.Payload)
			}
		}
	}
}

// Echo the request after routing and before any protocol translation.
type turnGuardEcho struct{ quotaAttemptIsolationExecutor }

func (*turnGuardEcho) Execute(_ context.Context, _ *Auth, req executor.Request, _ executor.Options) (executor.Response, error) {
	return executor.Response{Payload: req.Payload}, nil
}
func (e *turnGuardEcho) CountTokens(ctx context.Context, a *Auth, req executor.Request, opts executor.Options) (executor.Response, error) {
	return e.Execute(ctx, a, req, opts)
}
func (*turnGuardEcho) ExecuteStream(_ context.Context, _ *Auth, req executor.Request, _ executor.Options) (*executor.StreamResult, error) {
	ch := make(chan executor.StreamChunk, 1)
	ch <- executor.StreamChunk{Payload: req.Payload}
	close(ch)
	return &executor.StreamResult{Chunks: ch}, nil
}

func TestTurnGuardExecutionPaths(t *testing.T) {
	const model = "turn-guard-echo"
	for _, on := range []bool{false, true} {
		manager := NewManager(nil, nil, nil)
		manager.RegisterExecutor(&turnGuardEcho{})
		a := &Auth{ID: "turn-guard-echo", Provider: "codex", Status: StatusActive}
		if on {
			a.Metadata = map[string]any{"turn_guard": map[string]any{"enabled": true, "max-turns": 2}}
		}
		ctx := context.Background()
		if _, err := manager.Register(ctx, a); err != nil {
			t.Fatal(err)
		}
		registry.GetGlobalRegistry().RegisterClient(a.ID, a.Provider, []*registry.ModelInfo{{ID: model}})
		t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(a.ID) })
		req := executor.Request{Model: model, Payload: []byte(`{"messages":[{"role":"user","content":"a"},{"role":"assistant","content":"b"},{"role":"user","content":"c"},{"role":"assistant","content":"d"}]}`)}
		opts := executor.Options{SourceFormat: "openai", OriginalRequest: req.Payload}
		check := func(got []byte, err error) {
			t.Helper()
			if err != nil || bytes.Contains(got, []byte("turn-guard-checkpoint")) != on || (!on && !bytes.Equal(got, req.Payload)) {
				t.Fatalf("on=%v err=%v payload=%s", on, err, got)
			}
		}
		providers := []string{a.Provider}
		resp, err := manager.Execute(ctx, providers, req, opts)
		check(resp.Payload, err)
		resp, err = manager.ExecuteCount(ctx, providers, req, opts)
		check(resp.Payload, err)
		opts.Stream = true
		stream, err := manager.ExecuteStream(ctx, providers, req, opts)
		if err != nil {
			t.Fatal(err)
		}
		var payload []byte
		for chunk := range stream.Chunks {
			if chunk.Err != nil {
				t.Fatal(chunk.Err)
			}
			payload = append(payload, chunk.Payload...)
		}
		check(payload, nil)
	}
}
