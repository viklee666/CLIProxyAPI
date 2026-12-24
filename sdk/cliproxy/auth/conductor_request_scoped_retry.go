package auth

import (
	"context"
	"net/http"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

// requestScopedRetryBudget is shared by stream startup and bootstrap so changing
// the error delivery mechanism cannot restart the configured retry budget.
type requestScopedRetryBudget struct {
	used    int
	limit   int
	started bool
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
	logEntryWithRequestID(ctx).WithFields(map[string]any{
		"provider": auth.Provider, "credential": auth.Index, "reason": decision,
	}).Infof("request-scoped upstream retry status=%d retry=%d/%d", statusCodeFromError(err), used, limit)
}

// retryRequestScopedError delays credential accounting and failover until the
// matching rule's same-credential attempts finish. Unmatched errors retain the
// normal handling path. Cancellation never penalizes the credential.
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
		if !ok || rule.RetryCount <= 0 {
			if statusCodeFromError(err) == http.StatusBadGateway && auth.AuthSourceKind() == AuthSourceConfig {
				logScopedRetry(ctx, auth, err, "no_matching_retry", budget.used, budget.limit)
			}
			return err
		}
		if !budget.started {
			budget.started = true
			budget.limit = rule.RetryCount
		}
		if budget.used >= budget.limit {
			logScopedRetry(ctx, auth, err, "exhausted", budget.used, budget.limit)
			return err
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
