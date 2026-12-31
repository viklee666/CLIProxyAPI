package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

// BufferedStreamError marks an interrupted generation whose output was held
// entirely by the executor. A plain HTTP 502 must never use this retry budget.
type BufferedStreamError struct{ Err error }

func (e *BufferedStreamError) Error() string { return e.Err.Error() }
func (e *BufferedStreamError) Unwrap() error { return e.Err }

func scopedRetryCount(rule config.RequestScopedErrorRule, err error) (int, bool) {
	if _, held := errors.AsType[*BufferedStreamError](err); held {
		if rule.Status != http.StatusBadGateway {
			return 0, true
		}
		return rule.StreamRetryCount, true
	}
	return rule.RetryCount, false
}

// requestScopedRetryBudget is shared by stream startup and bootstrap so changing
// the error delivery mechanism cannot restart the configured retry budget.
type requestScopedRetryBudget struct {
	model     string
	ephemeral bool
	used      int
	limit     int
	started   bool
}

// Keep raw gateway bodies in upstream diagnostics only. A failed turn must
// still terminate with a protocol error, even if it can no longer be replayed.
func scopedGatewayError(auth *Auth, err error, matchedRetry bool) error {
	if !matchedRetry || auth.AuthSourceKind() != AuthSourceConfig || auth.Provider != "codex" || statusCodeFromError(err) != http.StatusBadGateway {
		return err
	}
	return &Error{HTTPStatus: http.StatusBadGateway, Code: "upstream_unavailable", Message: "Upstream generation could not be completed."}
}

func logScopedRetry(ctx context.Context, auth *Auth, err error, decision string, used, limit int) {
	if auth == nil {
		return
	}
	_, buffered := errors.AsType[*BufferedStreamError](err)
	logEntryWithRequestID(ctx).WithFields(map[string]any{
		"buffered_stream": buffered,
		"provider":        auth.Provider, "credential": auth.Index, "reason": decision,
	}).Infof("request-scoped upstream retry status=%d retry=%d/%d", statusCodeFromError(err), used, limit)
}

// A failed attempt is a scheduling sample even if the next one succeeds. Only
// the final outcome may change availability, run hooks or move session bindings.
func (m *Manager) recordScopedRetryFailure(auth *Auth, model string, err error) {
	if auth == nil || auth.ID == "" {
		return
	}
	result := Result{
		AuthID: auth.ID, Provider: auth.Provider, Model: model, Error: resultErrorFromError(err),
		CredentialVersion: auth.CredentialVersion, RegistrationEpoch: auth.RegistrationEpoch,
	}
	if isCanceledResult(result.Error) || antigravityTargetRejected(result) {
		return
	}
	result.captureConfiguredAccountID(auth)
	var snapshot *Auth
	release := m.lockAuthMutation(auth.ID)
	m.mu.Lock()
	if current := m.auths[auth.ID]; current != nil && !isStaleExecutionResult(result, current) {
		current.recordRecentRequest(time.Now(), false)
		current.Failed++
		snapshot = current.Clone()
	}
	m.mu.Unlock()
	release()
	if snapshot != nil {
		m.observeAdaptiveResult(result)
		m.publishErrorEvent(result, snapshot)
	}
}

// Only failures consumed by this loop are counted here. The caller handles
// unmatched, disabled and exhausted errors through its normal result path.
func (m *Manager) retryRequestScopedError(ctx context.Context, auth *Auth, err error, budget *requestScopedRetryBudget, attempt func(context.Context) error) error {
	for err != nil {
		if errCancel := requestCancellation(ctx, err); errCancel != nil {
			return errCancel
		}
		if isExplicitRequestStopWrapper(err) || cliproxyexecutor.RequestScopedRetriesDisabled(ctx) || cliproxyexecutor.RequiredUpstreamWebsocket(ctx) {
			logScopedRetry(ctx, auth, err, "disabled", budget.used, budget.limit)
			return err
		}
		rule, ok := matchRequestScopedErrorRule(auth, err, m.requestScopedErrorConfig(ctx))
		count, interrupted := scopedRetryCount(rule, err)
		if !ok || count <= 0 {
			if statusCodeFromError(err) == http.StatusBadGateway && auth.AuthSourceKind() == AuthSourceConfig {
				logScopedRetry(ctx, auth, err, "no_matching_retry", budget.used, budget.limit)
			}
			return err
		}
		if !budget.started {
			budget.started = true
			budget.limit = count
		} else if interrupted && count < budget.limit-budget.used {
			// An interruption may tighten a running HTTP budget, never reset it.
			budget.limit = budget.used + count
		}
		if budget.used >= budget.limit {
			logScopedRetry(ctx, auth, err, "exhausted", budget.used, budget.limit)
			return err
		}
		if !budget.ephemeral {
			m.recordScopedRetryFailure(auth, budget.model, err)
		}
		if rule.RetryIntervalSeconds > 0 {
			// Saturate before conversion to avoid duration overflow from external config.
			seconds := min(int64(rule.RetryIntervalSeconds), int64((1<<63-1)/int64(time.Second)))
			timer := time.NewTimer(time.Duration(seconds) * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		if errCtx := ctx.Err(); errCtx != nil {
			return errCtx
		}
		budget.used++
		logScopedRetry(ctx, auth, err, "retry", budget.used, budget.limit)
		attemptCtx := newUpstreamAttemptContext(ctx)
		err = markUpstreamExecutionAttemptFromContext(attemptCtx, attempt(attemptCtx))
	}
	return nil
}
