package auth

import (
	"context"
	"errors"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
	"github.com/tidwall/gjson"
)

type credentialFailoverContextKey struct{}
type requestScopedFailoverContextKey struct{}

func requestScopedFailoverExhausted(ctx context.Context) map[string]struct{} {
	if ctx == nil {
		return nil
	}
	exhausted, _ := ctx.Value(requestScopedFailoverContextKey{}).(map[string]struct{})
	return exhausted
}

// Stored credentials share the file-management surface regardless of storage backend.
func isStoredCredential(auth *Auth) bool {
	switch auth.AuthSourceKind() {
	case AuthSourceFile, AuthSourceGit, AuthSourceObjectStore, AuthSourcePostgres:
		return true
	default:
		return false
	}
}

// A non-nil set marks a stored-credential sweep. Only exhausted credentials
// are removed before tier selection; the normal tried set handles peer retries.
func credentialFailoverExhausted(ctx context.Context) map[string]struct{} {
	if ctx == nil {
		return nil
	}
	exhausted, _ := ctx.Value(credentialFailoverContextKey{}).(map[string]struct{})
	return exhausted
}

// A rule may switch credentials without enabling model fallback or retry rounds.
// Never replay pinned, committed or connection-bound requests.
func allowScopedFailover(ctx context.Context, opts cliproxyexecutor.Options, err error, action string, matched bool) bool {
	return matched && (action == RequestScopedActionContinue || action == RequestScopedActionContinueAndCooldown) &&
		!cliproxyexecutor.RequestScopedRetriesDisabled(ctx) && !cliproxyexecutor.RequiredUpstreamWebsocket(ctx) &&
		pinnedAuthIDFromMetadata(opts.Metadata) == "" && ctx.Err() == nil &&
		!isRequestStopError(err) && !isRequestTerminatedError(err)
}

// withRequestScopedFailover makes an explicit custom continue action eligible to
// cross priority tiers for this request, including API-key credentials.
func withRequestScopedFailover(ctx context.Context, auth *Auth, opts cliproxyexecutor.Options) context.Context {
	if auth == nil || pinnedAuthIDFromMetadata(opts.Metadata) != "" || cliproxyexecutor.RequestScopedRetriesDisabled(ctx) || cliproxyexecutor.RequiredUpstreamWebsocket(ctx) {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	exhausted := requestScopedFailoverExhausted(ctx)
	if exhausted == nil {
		exhausted = make(map[string]struct{})
		ctx = context.WithValue(ctx, requestScopedFailoverContextKey{}, exhausted)
	}
	exhausted[auth.ID] = struct{}{}
	return ctx
}

func credentialFailoverActive(ctx context.Context) bool {
	return credentialFailoverExhausted(ctx) != nil
}

// Activate only after a retryable credential failure, never after local admission,
// request policy rejection, cancellation, or an explicitly pinned execution.
func withCredentialFailover(ctx context.Context, auth *Auth, opts cliproxyexecutor.Options, err error) context.Context {
	if !isStoredCredential(auth) || pinnedAuthIDFromMetadata(opts.Metadata) != "" ||
		cliproxyexecutor.RequestRetriesDisabled(ctx) || err == nil || (ctx != nil && ctx.Err() != nil) ||
		isRequestStopError(err) || isRequestTerminatedError(err) || isRequestInvalidError(err) {
		return ctx
	}
	var localLimit *requestLimitError
	if errors.As(err, &localLimit) {
		return ctx
	}
	resultErr := resultErrorFromError(err)
	exhausted := isQuotaOrAuthFailure(resultErr) || isExplicitOverloadFailure(resultErr)
	if !exhausted && !isRequestRetryRoundError(err) {
		return ctx
	}
	if ctx == nil {
		ctx = context.Background()
	}
	exhaustedIDs := credentialFailoverExhausted(ctx)
	if exhaustedIDs == nil {
		exhaustedIDs = make(map[string]struct{})
		ctx = context.WithValue(ctx, credentialFailoverContextKey{}, exhaustedIDs)
	}
	if exhausted {
		exhaustedIDs[auth.ID] = struct{}{}
	}
	return ctx
}

// A completed credential sweep must not restart the same identities in an outer
// retry round. Keep the upstream status/body/headers through the existing wrapper.
func credentialFailoverTerminalError(ctx context.Context, err error) error {
	if credentialFailoverActive(ctx) || len(requestScopedFailoverExhausted(ctx)) > 0 {
		return wrapRequestStopError(err)
	}
	return err
}

// A generic gateway failure, even with Retry-After, does not establish that
// this credential is exhausted. Codex can also return a structured overload
// rejection before any output, with a 502 or 503 transport status.
func isExplicitOverloadFailure(err *Error) bool {
	if err == nil || err.HTTPStatus < 500 || err.HTTPStatus >= 600 {
		return false
	}
	body := gjson.Get(err.Message, "error")
	return err.Code == "server_is_overloaded" || body.Get("code").String() == "server_is_overloaded" || body.Get("type").String() == "overloaded_error"
}

// Called only for a blocked credential. Respect quota/auth, explicit operator
// cooldowns and pre-existing blocks without an error, but a transient cooldown
// must not demote the tier before its health window trips.
func credentialBlockUnlocksTier(auth *Auth, model string, now time.Time) bool {
	if isAuthBlockedByQuotaOrAuthForModel(auth, model, now) {
		return true
	}
	lastErr := auth.LastError
	if state := existingModelState(auth, model); state != nil {
		lastErr = state.LastError
	}
	return lastErr == nil || lastErr.Code == ErrorCodeForceCooldown || isExplicitOverloadFailure(lastErr)
}

func (m *Manager) credentialCandidatesForSelection(ctx context.Context, auths []*Auth, model string, metadata map[string]any, now time.Time) []*Auth {
	if pinnedAuthIDFromMetadata(metadata) != "" {
		return auths
	}
	var filtered []*Auth
	exhausted := credentialFailoverExhausted(ctx)
	ruleExhausted := requestScopedFailoverExhausted(ctx)
	for i, candidate := range auths {
		_, skip := exhausted[candidate.ID]
		if _, excluded := ruleExhausted[candidate.ID]; excluded {
			skip = true
		}
		if !skip && isStoredCredential(candidate) {
			checkModel := m.selectionModelForAuth(candidate, model)
			blocked, _, _ := isAuthBlockedForModel(candidate, checkModel, now)
			skip = blocked && credentialBlockUnlocksTier(candidate, checkModel, now)
		}
		if skip && filtered == nil {
			filtered = make([]*Auth, 0, len(auths)-1)
			filtered = append(filtered, auths[:i]...)
		} else if !skip && filtered != nil {
			filtered = append(filtered, candidate)
		}
	}
	if len(filtered) > 0 || (filtered != nil && (credentialFailoverActive(ctx) || len(ruleExhausted) > 0)) {
		return filtered
	}
	return auths
}
