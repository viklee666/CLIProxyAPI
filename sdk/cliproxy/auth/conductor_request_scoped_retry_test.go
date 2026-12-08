package auth

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	internalconfig "github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/registry"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

func TestRequestScopedRetryExecution(t *testing.T) {
	for _, provider := range []string{"codex", "claude", "gemini", "interactions", "vertex", "xai", "meta", "openai-compatible-test"} {
		for _, mode := range []string{"execute", "count", "stream-http", "stream-bootstrap", "stream-mixed"} {
			for _, action := range []string{"success", "stop", "stop-and-cooldown", "continue", "continue-and-cooldown"} {
				t.Run(provider+"/"+mode+"/"+action, func(t *testing.T) {
					m := NewManager(nil, &FillFirstSelector{}, nil)
					m.SetRetryConfig(2, 0, 0)
					ruleAction := action
					if action == "success" {
						ruleAction = "stop-and-cooldown"
					}
					rule := internalconfig.RequestScopedErrorRule{Status: 400, Match: []string{"matched rejection"}, Action: ruleAction, RetryCount: 2}
					high := &Auth{ID: t.Name() + "-high", Provider: provider, Status: StatusActive, Attributes: map[string]string{"priority": "10"}, Metadata: map[string]any{"request_scoped_errors": []internalconfig.RequestScopedErrorRule{rule}}}
					low := &Auth{ID: t.Name() + "-low", Provider: provider, Status: StatusActive}
					for _, a := range []*Auth{high, low} {
						if _, err := m.Register(WithSkipPersist(context.Background()), a); err != nil {
							t.Fatal(err)
						}
						registry.GetGlobalRegistry().RegisterClient(a.ID, provider, []*registry.ModelInfo{{ID: "retry-model"}})
						t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(a.ID) })
					}
					var calls []string
					call := func(ctx context.Context, a *Auth, _ cliproxyexecutor.Request, _ cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
						calls = append(calls, a.ID)
						cliproxyexecutor.MarkUpstreamAttempt(ctx)
						if a.ID == high.ID && !(action == "success" && len(calls) == 3) {
							// Intermediate errors must not cool or disable the credential.
							current, _ := m.GetByID(high.ID)
							if current.Disabled || current.LastError != nil || current.ModelStates["retry-model"] != nil {
								t.Fatal("credential penalized during internal retries")
							}
							return cliproxyexecutor.Response{}, customStatusError{code: 400, msg: "matched rejection"}
						}
						return cliproxyexecutor.Response{Payload: []byte(`{"ok":true}`)}, nil
					}
					executor := &customStreamMockExecutor{identifier: provider, mockCustomErrorExecutor: mockCustomErrorExecutor{executeFn: call, countFn: call}}
					executor.streamFn = func(ctx context.Context, a *Auth, req cliproxyexecutor.Request, opts cliproxyexecutor.Options) (*cliproxyexecutor.StreamResult, error) {
						resp, err := call(ctx, a, req, opts)
						if err != nil && (mode == "stream-http" || mode == "stream-mixed" && len(calls) == 1) {
							return nil, err
						}
						ch := make(chan cliproxyexecutor.StreamChunk, 1)
						ch <- cliproxyexecutor.StreamChunk{Payload: resp.Payload, Err: err}
						close(ch)
						return &cliproxyexecutor.StreamResult{Chunks: ch}, nil
					}
					m.RegisterExecutor(executor)
					req := cliproxyexecutor.Request{Model: "retry-model"}
					var err error
					switch mode {
					case "execute":
						_, err = m.Execute(context.Background(), []string{provider}, req, cliproxyexecutor.Options{})
					case "count":
						_, err = m.ExecuteCount(context.Background(), []string{provider}, req, cliproxyexecutor.Options{})
					default:
						var stream *cliproxyexecutor.StreamResult
						stream, err = m.ExecuteStream(context.Background(), []string{provider}, req, cliproxyexecutor.Options{})
						if stream != nil {
							for chunk := range stream.Chunks {
								if chunk.Err != nil {
									err = chunk.Err
								}
							}
						}
					}
					wantCalls := []string{high.ID, high.ID, high.ID}
					if strings.HasPrefix(action, "continue") {
						wantCalls = append(wantCalls, low.ID)
					}
					if !reflect.DeepEqual(calls, wantCalls) {
						t.Fatalf("calls=%v, want %v", calls, wantCalls)
					}
					wantError := strings.HasPrefix(action, "stop")
					if (err != nil) != wantError {
						t.Fatalf("error=%v, want error=%v", err, wantError)
					}
					current, _ := m.GetByID(high.ID)
					state := current.ModelStates["retry-model"]
					cooling := current.Unavailable || state != nil && state.Unavailable
					if cooling != strings.HasSuffix(action, "cooldown") {
						t.Fatalf("cooling=%v for %s", cooling, action)
					}
				})
			}
		}
	}
}

func TestRequestScopedRetryDelayAndCancellation(t *testing.T) {
	for _, cancelWait := range []bool{false, true} {
		t.Run(map[bool]string{false: "delay", true: "cancellation"}[cancelWait], func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				m := NewManager(nil, nil, nil)
				auth := &Auth{Metadata: map[string]any{"request_scoped_errors": []internalconfig.RequestScopedErrorRule{{Status: 503, Match: []string{"busy"}, Action: "stop", RetryCount: 2, RetryIntervalSeconds: 3}}}}
				done := make(chan error, 1)
				calls := 0
				start := time.Now()
				go func() {
					var budget requestScopedRetryBudget
					done <- m.retryRequestScopedError(ctx, auth, customStatusError{code: 503, msg: "busy"}, &budget, func(context.Context) error {
						calls++
						if calls == 1 {
							return customStatusError{code: 503, msg: "busy"}
						}
						return nil
					})
				}()
				if cancelWait {
					synctest.Wait()
					cancel()
				}
				err := <-done
				if cancelWait {
					if !errors.Is(err, context.Canceled) || calls != 0 {
						t.Fatalf("error=%v calls=%d", err, calls)
					}
				} else if err != nil || calls != 2 || time.Since(start) != 6*time.Second {
					t.Fatalf("error=%v calls=%d elapsed=%v", err, calls, time.Since(start))
				}
			})
		})
	}
}

func TestRequestScopedRetryOAuthDefaultsRespectDisabledRetries(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		m := NewManager(nil, nil, nil)
		m.SetConfig(&internalconfig.Config{OAuthRequestScopedErrors: map[string][]internalconfig.RequestScopedErrorRule{
			"codex": {{Status: 503, Match: []string{"busy"}, Action: "stop", RetryCount: 2}},
		}})
		auth := &Auth{Provider: "codex", Attributes: map[string]string{"auth_kind": "oauth", AttributeSourceBackend: AuthSourceFile}}
		ctx := cliproxyexecutor.WithRequestRetryState(context.Background())
		if disabled {
			cliproxyexecutor.DisableRequestRetries(ctx)
		}
		var budget requestScopedRetryBudget
		calls := 0
		err := m.retryRequestScopedError(ctx, auth, customStatusError{code: 503, msg: "busy"}, &budget, func(context.Context) error { calls++; return nil })
		if disabled && (calls != 0 || statusCodeFromError(err) != 503) || !disabled && (calls != 1 || err != nil) {
			t.Fatalf("disabled=%v calls=%d error=%v", disabled, calls, err)
		}
	}
}

func TestRequestScopedRetryStopsWhenErrorNoLongerMatches(t *testing.T) {
	m := NewManager(nil, nil, nil)
	auth := &Auth{Metadata: map[string]any{"request_scoped_errors": []internalconfig.RequestScopedErrorRule{{Status: 503, Match: []string{"busy"}, Action: "stop", RetryCount: 5}}}}
	var budget requestScopedRetryBudget
	calls := 0
	err := m.retryRequestScopedError(context.Background(), auth, customStatusError{code: 503, msg: "busy"}, &budget, func(context.Context) error { calls++; return customStatusError{code: 403, msg: "denied"} })
	if calls != 1 || statusCodeFromError(err) != 403 {
		t.Fatalf("calls=%d error=%v", calls, err)
	}
}
