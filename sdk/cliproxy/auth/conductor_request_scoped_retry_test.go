package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MoeForge/moego/json"
	internalconfig "github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/redisqueue"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/registry"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executionregistry"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

func TestConfigProviderRequestScopedRetryExecution(t *testing.T) {
	for _, homeMode := range []bool{false, true} {
		for _, mode := range []string{"execute", "count", "stream-http", "stream-bootstrap", "stream-mixed"} {
			for _, outcome := range []string{"success", "stop", "stop-and-cooldown", "continue", "continue-and-cooldown", "disabled", "bound"} {
				t.Run(fmt.Sprintf("home=%t/%s/%s", homeMode, mode, outcome), func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						const provider, model = "codex", "config-scoped-retry-model"
						action := outcome
						if outcome == "success" {
							action = "stop-and-cooldown"
						} else if outcome == "disabled" || outcome == "bound" {
							action = "continue"
						}
						primary := &Auth{
							ID: t.Name() + "-primary", Provider: provider, Status: StatusActive,
							Attributes: map[string]string{AttributeSource: "config:codex[0]", AttributeAuthKind: AuthKindAPIKey, "priority": "10"},
							Metadata: map[string]any{"request_scoped_errors": []internalconfig.RequestScopedErrorRule{{
								Status: http.StatusUnauthorized, Action: action,
								RetryCount: 5, RetryIntervalSeconds: 1,
							}}},
						}
						backup := &Auth{ID: t.Name() + "-backup", Provider: provider, Status: StatusActive}
						m := NewManager(nil, &FillFirstSelector{}, nil)
						m.SetConfig(&internalconfig.Config{Home: internalconfig.HomeConfig{Enabled: homeMode}})
						m.SetRetryConfig(8, 0, 0)
						for _, a := range []*Auth{primary, backup} {
							if _, errRegister := m.Register(WithSkipPersist(context.Background()), a); errRegister != nil {
								t.Fatal(errRegister)
							}
							registry.GetGlobalRegistry().RegisterClient(a.ID, provider, []*registry.ModelInfo{{ID: model}})
							t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(a.ID) })
						}
						if homeMode {
							response, errMarshal := json.Marshal(homeAuthDispatchResponse{Auth: *primary})
							if errMarshal != nil {
								t.Fatal(errMarshal)
							}
							backupResponse, errBackup := json.Marshal(homeAuthDispatchResponse{Auth: *backup})
							if errBackup != nil {
								t.Fatal(errBackup)
							}
							m.PublishHomeDispatch(&fixtureHomeDispatcher{payloads: [][]byte{response, backupResponse}}, executionregistry.New(), 1)
						}
						calls, backupCalls := 0, 0
						call := func(ctx context.Context, a *Auth, _ cliproxyexecutor.Request, _ cliproxyexecutor.Options) (cliproxyexecutor.Response, error) {
							if a.ID == backup.ID {
								backupCalls++
								if calls != 6 {
									t.Fatalf("failover after %d primary calls, want 6", calls)
								}
								return cliproxyexecutor.Response{Payload: []byte(`{"ok":true}`)}, nil
							}
							calls++
							if a.ID != primary.ID || !cliproxyexecutor.RequestRetriesDisabled(ctx) {
								t.Fatal("custom retries changed credential or enabled ordinary retries")
							}
							cliproxyexecutor.MarkUpstreamAttempt(ctx)
							if !homeMode {
								current, _ := m.GetByID(primary.ID)
								if current.Disabled || current.LastError != nil || current.ModelStates[model] != nil {
									t.Fatal("credential penalized before custom retries finished")
								}
							}
							if outcome == "success" && calls == 3 {
								return cliproxyexecutor.Response{Payload: []byte(`{"ok":true}`)}, nil
							}
							return cliproxyexecutor.Response{}, customStatusError{code: http.StatusUnauthorized, msg: "matched rejection"}
						}
						executor := &customStreamMockExecutor{identifier: provider, mockCustomErrorExecutor: mockCustomErrorExecutor{executeFn: call, countFn: call}}
						executor.streamFn = func(ctx context.Context, a *Auth, req cliproxyexecutor.Request, opts cliproxyexecutor.Options) (*cliproxyexecutor.StreamResult, error) {
							resp, errStream := call(ctx, a, req, opts)
							if errStream != nil && (mode == "stream-http" || mode == "stream-mixed" && calls == 1) {
								return nil, errStream
							}
							chunks := make(chan cliproxyexecutor.StreamChunk, 1)
							chunks <- cliproxyexecutor.StreamChunk{Payload: resp.Payload, Err: errStream}
							close(chunks)
							return &cliproxyexecutor.StreamResult{Chunks: chunks}, nil
						}
						m.RegisterExecutor(executor)
						ctx := cliproxyexecutor.WithRequestRetryState(t.Context())
						if outcome == "disabled" {
							cliproxyexecutor.DisableRequestRetries(ctx)
						} else if outcome == "bound" {
							ctx = cliproxyexecutor.WithRequiredUpstreamWebsocket(ctx)
						}
						start := time.Now()
						req := cliproxyexecutor.Request{Model: model}
						var err error
						switch mode {
						case "execute":
							_, err = m.Execute(ctx, []string{provider}, req, cliproxyexecutor.Options{})
						case "count":
							_, err = m.ExecuteCount(ctx, []string{provider}, req, cliproxyexecutor.Options{})
						default:
							var stream *cliproxyexecutor.StreamResult
							stream, err = m.ExecuteStream(ctx, []string{provider}, req, cliproxyexecutor.Options{})
							if stream != nil {
								for chunk := range stream.Chunks {
									if chunk.Err != nil {
										err = chunk.Err
									}
								}
							}
						}
						wantCalls := 6
						if outcome == "success" {
							wantCalls = 3
						} else if outcome == "disabled" || outcome == "bound" {
							wantCalls = 1
						}
						if calls != wantCalls || time.Since(start) != time.Duration(wantCalls-1)*time.Second {
							t.Fatalf("calls=%d elapsed=%v, want %d calls one second apart", calls, time.Since(start), wantCalls)
						}
						wantBackup := 0
						if strings.HasPrefix(outcome, "continue") {
							wantBackup = 1
						}
						if backupCalls != wantBackup {
							t.Fatalf("backup calls=%d, want %d", backupCalls, wantBackup)
						}
						wantSuccess := outcome == "success" || wantBackup == 1
						if wantSuccess && err != nil || !wantSuccess && statusCodeFromError(err) != http.StatusUnauthorized {
							t.Fatalf("error=%v for %s", err, outcome)
						}
					})
				})
			}
		}
	}
}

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
					var failures int64
					for _, bucket := range current.RecentRequestsSnapshot(time.Now()) {
						failures += bucket.Failed
					}
					wantFailures := int64(3)
					if action == "success" {
						wantFailures--
					}
					if current.Failed != wantFailures || failures != wantFailures {
						t.Fatalf("failed=%d recent=%d want=%d", current.Failed, failures, wantFailures)
					}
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

func TestScopedRetryOnlyRecordsConsumedFailures(t *testing.T) {
	withEnabledErrorQueue(t)
	subscriber, unsubscribe := redisqueue.SubscribeErrors()
	defer unsubscribe()
	selector := NewAdaptiveSelector(internalconfig.AdaptiveRoutingConfig{})
	m := NewManager(nil, selector, nil)
	a, err := m.Register(WithSkipPersist(t.Context()), &Auth{
		ID: t.Name(), Provider: "codex", Status: StatusActive,
		Metadata: map[string]any{"request_scoped_errors": []internalconfig.RequestScopedErrorRule{{Status: 502, Action: "stop-and-cooldown", RetryCount: 1}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	budget := requestScopedRetryBudget{model: "retry-model"}
	failure := customStatusError{code: 502, msg: "gateway failure"}
	err = m.retryRequestScopedError(t.Context(), a, failure, &budget, func(context.Context) error {
		var event errorEvent
		if errDecode := json.Unmarshal(requireErrorSubscriberPayload(t, subscriber), &event); errDecode != nil {
			t.Fatal(errDecode)
		}
		if event.AuthID != a.ID || event.Model != budget.model || event.StatusCode != 502 || event.AuthStatus.Unavailable || event.AuthStatus.Disabled {
			t.Fatalf("unexpected intermediate error event: %+v", event)
		}
		return failure
	})
	if statusCodeFromError(err) != 502 || budget.used != 1 {
		t.Fatalf("unexpected retry result: %v, used=%d", err, budget.used)
	}
	current, _ := m.GetByID(a.ID)
	scores := selector.Scores("codex", budget.model, []*Auth{current})
	if current.Failed != 1 || current.LastError != nil || len(scores) != 1 || scores[0].OutcomeSamples != 1 || scores[0].ErrorRate != 1 {
		t.Fatalf("expected only the consumed failure before final accounting: failed=%d scores=%+v", current.Failed, scores)
	}
	select {
	case <-subscriber:
		t.Fatal("exhausted error was published before terminal result handling")
	default:
	}
}

func TestStreamBootstrapPreservesCommitMarker(t *testing.T) {
	for _, withPayload := range []bool{false, true} {
		ch := make(chan cliproxyexecutor.StreamChunk, 2)
		ch <- cliproxyexecutor.StreamChunk{Committed: true}
		if withPayload {
			ch <- cliproxyexecutor.StreamChunk{Payload: []byte("translated")}
		}
		close(ch)
		buffered, closed, committed, err := readStreamBootstrapWithCommit(t.Context(), ch)
		if !committed || withPayload && (closed || err != nil || len(buffered) != 1 || !buffered[0].Committed) || !withPayload && (!closed || statusCodeFromError(err) != 502) {
			t.Fatalf("lost commit: payload=%v closed=%v committed=%v err=%v", withPayload, closed, committed, err)
		}
	}
}

func TestRequestScopedRetryDelayAndCancellation(t *testing.T) {
	for _, source := range []string{AuthSourceFile, AuthSourceConfig} {
		for _, cancelWait := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/cancel=%t", source, cancelWait), func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					ctx, cancel := context.WithCancel(cliproxyexecutor.WithRequestRetryState(t.Context()))
					defer cancel()
					m := NewManager(nil, nil, nil)
					auth := &Auth{
						Attributes: map[string]string{AttributeSourceBackend: source},
						Metadata:   map[string]any{"request_scoped_errors": []internalconfig.RequestScopedErrorRule{{Status: 503, Match: []string{"busy"}, Action: "stop", RetryCount: 2, RetryIntervalSeconds: 3}}},
					}
					if _, errPrepare := m.prepareRequestAuth(ctx, nil, auth); errPrepare != nil {
						t.Fatal(errPrepare)
					}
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
}

func TestRequestScopedRetryOAuthDefaultsRespectDisabledRetries(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		m := NewManager(nil, nil, nil)
		m.SetConfig(&internalconfig.Config{OAuthRequestScopedErrors: map[string][]internalconfig.RequestScopedErrorRule{
			"codex": {{Status: 503, Action: "stop", RetryCount: 2}},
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
