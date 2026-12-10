package auth

import (
	"context"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

// requestScopedRetryBudget is shared by stream startup and bootstrap so changing
// the error delivery mechanism cannot restart the configured retry budget.
type requestScopedRetryBudget struct {
	used    int
	limit   int
	started bool
}

// retryRequestScopedError delays credential accounting and failover until the
// matching rule's same-credential attempts finish. Unmatched errors retain the
// normal handling path. Cancellation never penalizes the credential.
func (m *Manager) retryRequestScopedError(ctx context.Context, auth *Auth, err error, budget *requestScopedRetryBudget, attempt func(context.Context) error) error {
	for err != nil {
		if errCancel := requestCancellation(ctx, err); errCancel != nil {
			return errCancel
		}
		if cliproxyexecutor.RequestScopedRetriesDisabled(ctx) {
			return err
		}
		rule, ok := matchRequestScopedErrorRule(auth, err, m.runtimeConfigSnapshot())
		if !ok || rule.RetryCount <= 0 {
			return err
		}
		if !budget.started {
			budget.started = true
			budget.limit = rule.RetryCount
		}
		if budget.used >= budget.limit {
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
		attemptCtx := newUpstreamAttemptContext(ctx)
		err = markUpstreamExecutionAttemptFromContext(attemptCtx, attempt(attemptCtx))
	}
	return nil
}
