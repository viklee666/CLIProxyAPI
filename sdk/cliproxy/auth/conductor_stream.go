package auth

import (
	"context"
	"net/http"
	"strings"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

func discardStreamChunks(ch <-chan cliproxyexecutor.StreamChunk) {
	if ch == nil {
		return
	}
	go func() {
		for range ch {
		}
	}()
}

// Carry the decision across the model pool boundary. A sanitized 502 may
// no longer contain the body that matched the rule.
type scopedStreamFailover struct{ error }

func (e scopedStreamFailover) Unwrap() error { return e.error }

type streamBootstrapError struct {
	cause   error
	headers http.Header
}

func cloneHTTPHeader(headers http.Header) http.Header {
	if headers == nil {
		return nil
	}
	return headers.Clone()
}

func newStreamBootstrapError(err error, headers http.Header) error {
	if err == nil {
		return nil
	}
	upstreamAttempt := hasUpstreamExecutionAttempt(err)
	err = unwrapUpstreamExecutionAttempt(err)
	bootstrapErr := &streamBootstrapError{
		cause:   err,
		headers: cloneHTTPHeader(headers),
	}
	if upstreamAttempt {
		return markUpstreamExecutionAttempt(bootstrapErr)
	}
	return bootstrapErr
}

func (e *streamBootstrapError) Error() string {
	if e == nil || e.cause == nil {
		return ""
	}
	return e.cause.Error()
}

func (e *streamBootstrapError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

func (e *streamBootstrapError) Headers() http.Header {
	if e == nil {
		return nil
	}
	return cloneHTTPHeader(e.headers)
}

func streamErrorResult(headers http.Header, err error) *cliproxyexecutor.StreamResult {
	ch := make(chan cliproxyexecutor.StreamChunk, 1)
	ch <- cliproxyexecutor.StreamChunk{Err: err}
	close(ch)
	return &cliproxyexecutor.StreamResult{
		Headers: cloneHTTPHeader(headers),
		Chunks:  ch,
	}
}

func validateStreamResult(result *cliproxyexecutor.StreamResult, err error) (*cliproxyexecutor.StreamResult, error) {
	if err != nil {
		return result, err
	}
	if result == nil || result.Chunks == nil {
		return result, &Error{Code: "empty_stream", Message: "upstream stream has no source", Retryable: true}
	}
	return result, nil
}

func emptyStreamResult(result *cliproxyexecutor.StreamResult) *cliproxyexecutor.StreamResult {
	if result != nil {
		return result
	}
	return &cliproxyexecutor.StreamResult{}
}

func retryStreamBootstrap(ctx context.Context, executor ProviderExecutor, auth *Auth, execReq cliproxyexecutor.Request, execOpts cliproxyexecutor.Options) (*cliproxyexecutor.StreamResult, []cliproxyexecutor.StreamChunk, bool, error) {
	streamResult, errStream := executor.ExecuteStream(ctx, auth, execReq, execOpts)
	errStream = markUpstreamExecutionAttemptFromContext(ctx, errStream)
	streamResult, errStream = validateStreamResult(streamResult, errStream)
	errStream = markUpstreamExecutionAttemptFromContext(ctx, errStream)
	if errStream != nil {
		return streamResult, nil, false, errStream
	}
	buffered, closed, bootstrapErr := readStreamBootstrap(ctx, streamResult.Chunks)
	bootstrapErr = markUpstreamExecutionAttemptFromContext(ctx, bootstrapErr)
	return streamResult, buffered, closed, bootstrapErr
}

func readStreamBootstrap(ctx context.Context, ch <-chan cliproxyexecutor.StreamChunk) ([]cliproxyexecutor.StreamChunk, bool, error) {
	if ch == nil {
		return nil, true, nil
	}
	buffered := make([]cliproxyexecutor.StreamChunk, 0, 1)
	for {
		var (
			chunk cliproxyexecutor.StreamChunk
			ok    bool
		)
		if ctx != nil {
			select {
			case <-ctx.Done():
				return nil, false, ctx.Err()
			case chunk, ok = <-ch:
			}
		} else {
			chunk, ok = <-ch
		}
		if !ok {
			return buffered, true, nil
		}
		if chunk.Err != nil {
			return nil, false, chunk.Err
		}
		if len(chunk.Payload) == 0 && !chunk.Committed {
			continue
		}
		buffered = append(buffered, chunk)
		if len(chunk.Payload) > 0 || chunk.Committed {
			return buffered, false, nil
		}
	}
}

func (m *Manager) wrapStreamResult(ctx context.Context, auth *Auth, provider, resultModel, routeModel string, headers http.Header, buffered []cliproxyexecutor.StreamChunk, remaining <-chan cliproxyexecutor.StreamChunk, aliasResult OAuthModelAliasResult, ephemeralResult bool, opts cliproxyexecutor.Options, onDone func()) *cliproxyexecutor.StreamResult {
	out := make(chan cliproxyexecutor.StreamChunk)
	streamStart := time.Now()
	go func() {
		defer close(out)
		if onDone != nil {
			defer onDone()
		}
		var failed bool
		var committed bool
		var sawCompleted, sawIncomplete bool
		forward := true
		var rewriter *StreamRewriter
		if aliasResult.ForceMapping && strings.TrimSpace(aliasResult.OriginalAlias) != "" {
			rewriter = NewStreamRewriter(StreamRewriteOptions{RewriteModel: aliasResult.OriginalAlias})
		}
		emit := func(chunk cliproxyexecutor.StreamChunk) bool {
			committed = committed || chunk.Committed
			completedChunk, incompleteChunk := streamPayloadCompletionFlags(chunk.Payload)
			sawCompleted = sawCompleted || completedChunk
			sawIncomplete = sawIncomplete || incompleteChunk
			if chunk.Err != nil && !failed && requestCancellation(ctx, chunk.Err) == nil {
				entry := logEntryWithRequestID(ctx)
				warnLogUpstreamFailure(ctx, entry, provider, resultModel, auth, time.Since(streamStart), chunk.Err)
				rerr := resultErrorFromError(chunk.Err)
				rule, okAction := matchRequestScopedErrorRule(auth, chunk.Err, m.runtimeConfigSnapshot())
				result := Result{AuthID: auth.ID, Provider: provider, Model: resultModel, RouteModel: routeModel, Success: false, Error: rerr, Options: opts}
				result.RetryAfter = retryAfterFromError(chunk.Err)
				result.CredentialScope = isCredentialScopedError(chunk.Err)
				applyRequestScopedActionToResult(rule.Action, okAction, &result)
				m.recordExecutionResult(ctx, result, auth, ephemeralResult)
				if okAction && rule.RetryCount > 0 {
					logScopedRetry(ctx, auth, chunk.Err, "stream_started", 0, rule.RetryCount)
					chunk.Err = scopedGatewayError(auth, chunk.Err, true)
				}
			}
			if !forward {
				return false
			}
			if chunk.Err != nil {
				failed = true
				if committed {
					// Record the upstream failure before preventing outer bootstrap replay.
					chunk.Err = wrapRequestStopError(chunk.Err)
				}
				if ctx == nil {
					out <- chunk
					return true
				}
				select {
				case <-ctx.Done():
					forward = false
					return false
				case out <- chunk:
					return true
				}
			}
			if len(chunk.Payload) == 0 && !chunk.Committed {
				return true
			}
			payload := rewriteForceMappedStreamChunk(rewriter, chunk.Payload)
			if len(payload) == 0 && !chunk.Committed {
				return true
			}
			chunk.Payload = payload
			if ctx == nil {
				out <- chunk
				return true
			}
			select {
			case <-ctx.Done():
				forward = false
				return false
			case out <- chunk:
				return true
			}
		}
		for _, chunk := range buffered {
			if ok := emit(chunk); !ok {
				discardStreamChunks(remaining)
				return
			}
		}
		var done <-chan struct{}
		if ctx != nil {
			done = ctx.Done()
		}
		for remaining != nil {
			select {
			case <-done:
				discardStreamChunks(remaining)
				return
			case chunk, ok := <-remaining:
				if !ok {
					remaining = nil
				} else if !emit(chunk) {
					discardStreamChunks(remaining)
					return
				}
			}
		}
		if tail := finishForceMappedStreamChunks(rewriter); len(tail) > 0 {
			tailChunk := cliproxyexecutor.StreamChunk{Payload: tail}
			if !emit(tailChunk) {
				return
			}
		}
		if !failed && requestCancellation(ctx, nil) == nil {
			m.recordExecutionResult(ctx, Result{AuthID: auth.ID, Provider: provider, Model: resultModel, RouteModel: routeModel, Success: true, CompletedResponse: sawCompleted && !sawIncomplete, Options: opts}, auth, ephemeralResult)
		}
	}()
	return &cliproxyexecutor.StreamResult{Headers: headers, Chunks: out}
}

// onDone, when set, is invoked once the wrapped stream finishes or the attempt fails, so
// callers can release per-attempt resources that outlive this function on the success path.
func (m *Manager) executeStreamWithModelPool(ctx context.Context, executor ProviderExecutor, auth *Auth, provider string, req cliproxyexecutor.Request, opts cliproxyexecutor.Options, routeModel, executionModel string, execModels []string, pooled bool, aliasResult OAuthModelAliasResult, routing *apiKeyModelRoutingSnapshot, allowRetry bool, ephemeralResult bool, onDone func()) (*cliproxyexecutor.StreamResult, error) {
	handedOff := false
	defer func() {
		if !handedOff && onDone != nil {
			onDone()
		}
	}()
	if executor == nil {
		return nil, &Error{Code: "executor_not_found", Message: "executor not registered"}
	}
	ctx = contextWithRequestedModelAlias(ctx, opts, routeModel)
	if cliproxyexecutor.RequestRetriesDisabled(ctx) {
		allowRetry = false
	}
	var lastErr error
	var upstreamErr error
	didRefreshOnUnauthorized := false
	didRecoverRequestAuth := false
	for idx, execModel := range execModels {
		ctx = newUpstreamAttemptContext(ctx)
		resultModel := m.stateModelForExecution(auth, routeModel, execModel, pooled)
		execReq := req
		execReq.Model = execModel
		if executionModel != "" {
			execReq.Model = executionModel
		}
		execOpts := opts
		var errIntercept error
		execReq, execOpts, errIntercept = applyRequestAfterAuthInterceptor(ctx, executor, provider, auth, execReq, execOpts, requestedModelAliasFromOptions(execOpts, routeModel))
		if errIntercept != nil {
			return nil, errIntercept
		}
		if executionModel == "" {
			execReq = attachResolvedAPIKeyModelInfo(routing, execReq, auth, routeModel, execModel)
		}
		if errCtx := ctx.Err(); errCtx != nil {
			return nil, errCtx
		}
		entry := logEntryWithRequestID(ctx)
		payload := execOpts.OriginalRequest
		if len(payload) == 0 {
			payload = execReq.Payload
		}
		execOpts.Metadata = ensureCanonicalSessionMetadata(execOpts.Metadata, execOpts.Headers, payload)
		ctx = syncMetadataSessionToContext(ctx, execOpts.Metadata)
		startStream := time.Now()
		streamResult, errStream := executor.ExecuteStream(ctx, auth, execReq, execOpts)
		errStream = markUpstreamExecutionAttemptFromContext(ctx, errStream)
		if hasUpstreamExecutionAttempt(errStream) {
			upstreamErr = errStream
		}
		durationStream := time.Since(startStream)
		if errStream != nil {
			if errCtx := ctx.Err(); errCtx != nil {
				return nil, errCtx
			}
			// Agent Identity assertions are repaired per request before falling back to OAuth refresh.
			if recovered, okRecover, errRecover := m.tryRecoverRequestAuth(ctx, executor, auth, errStream, didRecoverRequestAuth); okRecover {
				didRecoverRequestAuth = true
				if errRecover != nil {
					errStream = errRecover
				} else {
					auth = recovered
					publishSelectedAuthMetadata(execOpts.Metadata, auth)
					ctx = newUpstreamAttemptContext(ctx)
					streamResult, errStream = executor.ExecuteStream(ctx, auth, execReq, execOpts)
					errStream = markUpstreamExecutionAttemptFromContext(ctx, errStream)
					if hasUpstreamExecutionAttempt(errStream) {
						upstreamErr = errStream
					}
				}
			}
		}
		if errStream != nil {
			if errCtx := ctx.Err(); errCtx != nil {
				return nil, errCtx
			}
			if allowRetry && !ephemeralResult {
				alreadyTried := didRefreshOnUnauthorized
				refreshed, okRefresh := m.tryRefreshAfterUnauthorized(newUpstreamAttemptContext(ctx), auth, errStream, alreadyTried)
				if okRefresh {
					auth = refreshed
					publishSelectedAuthMetadata(execOpts.Metadata, auth)
					didRefreshOnUnauthorized = true
					ctx = newUpstreamAttemptContext(ctx)
					ctx = syncMetadataSessionToContext(ctx, execOpts.Metadata)
					startRetry := time.Now()
					streamResult, errStream = executor.ExecuteStream(ctx, auth, execReq, execOpts)
					errStream = markUpstreamExecutionAttemptFromContext(ctx, errStream)
					if hasUpstreamExecutionAttempt(errStream) {
						upstreamErr = errStream
					}
					durationRetry := time.Since(startRetry)
					if errStream != nil {
						warnLogUpstreamFailure(ctx, entry, provider, execModel, auth, durationRetry, errStream)
						if errCtx := ctx.Err(); errCtx != nil {
							return nil, errCtx
						}
					}
				} else {
					warnLogUpstreamFailure(ctx, entry, provider, execModel, auth, durationStream, errStream)
				}
			} else {
				warnLogUpstreamFailure(ctx, entry, provider, execModel, auth, durationStream, errStream)
			}
		}
		var ruleRetryBudget requestScopedRetryBudget
		errStream = m.retryRequestScopedError(ctx, auth, errStream, &ruleRetryBudget, func(retryCtx context.Context) error {
			if streamResult != nil {
				discardStreamChunks(streamResult.Chunks)
			}
			var retryErr error
			streamResult, retryErr = executor.ExecuteStream(retryCtx, auth, execReq, execOpts)
			streamResult, retryErr = validateStreamResult(streamResult, retryErr)
			return retryErr
		})
		if hasUpstreamExecutionAttempt(errStream) {
			upstreamErr = errStream
		}
		if errCancel := requestCancellation(ctx, errStream); errCancel != nil {
			if streamResult != nil {
				discardStreamChunks(streamResult.Chunks)
			}
			return nil, errCancel
		}
		streamResult, errStream = validateStreamResult(streamResult, errStream)
		errStream = markUpstreamExecutionAttemptFromContext(ctx, errStream)
		if errStream != nil {
			rerr := resultErrorFromError(errStream)
			action, okAction := matchRequestScopedErrorAction(auth, errStream, m.runtimeConfigSnapshot())
			result := Result{AuthID: auth.ID, Provider: provider, Model: resultModel, RouteModel: routeModel, Success: false, Error: rerr, Options: execOpts}
			result.RetryAfter = retryAfterFromError(errStream)
			if isCredentialScopedError(errStream) {
				result.CredentialScope = true
			}
			applyRequestScopedActionToResult(action, okAction, &result)
			m.recordExecutionResult(ctx, result, auth, ephemeralResult)
			if cliproxyexecutor.RequestRetriesDisabled(ctx) {
				terminal := scopedGatewayError(auth, errStream, okAction && ruleRetryBudget.used > 0)
				if allowScopedFailover(ctx, opts, errStream, action, okAction) {
					return nil, scopedStreamFailover{terminal}
				}
				return nil, terminal
			}
			if okAction {
				if isRequestScopedStop(action, okAction) {
					return nil, wrapRequestStopError(errStream)
				}
				lastErr = errStream
				if result.CredentialScope {
					return nil, preferredExecutionAttemptError(errStream, upstreamErr)
				}
				continue
			}
			if isRequestInvalidError(errStream) {
				return nil, errStream
			}
			lastErr = errStream
			if result.CredentialScope {
				return nil, preferredExecutionAttemptError(errStream, upstreamErr)
			}
			continue
		}

		buffered, closed, bootstrapErr := readStreamBootstrap(ctx, streamResult.Chunks)
		bootstrapErr = markUpstreamExecutionAttemptFromContext(ctx, bootstrapErr)
		if hasUpstreamExecutionAttempt(bootstrapErr) {
			upstreamErr = newStreamBootstrapError(bootstrapErr, streamResult.Headers)
		}
		if bootstrapErr != nil {
			if errCtx := ctx.Err(); errCtx != nil {
				discardStreamChunks(streamResult.Chunks)
				return nil, errCtx
			}
			// Agent Identity assertions are repaired per request before falling back to OAuth refresh.
			if recovered, okRecover, errRecover := m.tryRecoverRequestAuth(ctx, executor, auth, bootstrapErr, didRecoverRequestAuth); okRecover {
				didRecoverRequestAuth = true
				if errRecover != nil {
					bootstrapErr = errRecover
				} else {
					discardStreamChunks(streamResult.Chunks)
					auth = recovered
					publishSelectedAuthMetadata(execOpts.Metadata, auth)
					ctx = newUpstreamAttemptContext(ctx)
					retryStream, retryBuffered, retryClosed, retryErr := retryStreamBootstrap(ctx, executor, auth, execReq, execOpts)
					if retryErr != nil {
						if errCtx := ctx.Err(); errCtx != nil {
							if retryStream != nil {
								discardStreamChunks(retryStream.Chunks)
							}
							return nil, errCtx
						}
						bootstrapErr = retryErr
						streamResult = emptyStreamResult(retryStream)
					} else {
						streamResult = retryStream
						buffered = retryBuffered
						closed = retryClosed
						bootstrapErr = nil
					}
				}
			}
		}
		if bootstrapErr != nil {
			if errCtx := ctx.Err(); errCtx != nil {
				discardStreamChunks(streamResult.Chunks)
				return nil, errCtx
			}
			if allowRetry && !ephemeralResult {
				alreadyTried := didRefreshOnUnauthorized
				refreshed, okRefresh := m.tryRefreshAfterUnauthorized(newUpstreamAttemptContext(ctx), auth, bootstrapErr, alreadyTried)
				if okRefresh {
					discardStreamChunks(streamResult.Chunks)
					auth = refreshed
					publishSelectedAuthMetadata(execOpts.Metadata, auth)
					didRefreshOnUnauthorized = true
					ctx = newUpstreamAttemptContext(ctx)
					startRetry := time.Now()
					retryStream, retryBuffered, retryClosed, retryErr := retryStreamBootstrap(ctx, executor, auth, execReq, execOpts)
					if retryErr != nil {
						if errCtx := ctx.Err(); errCtx != nil {
							if retryStream != nil {
								discardStreamChunks(retryStream.Chunks)
							}
							return nil, errCtx
						}
						bootstrapErr = retryErr
						warnLogUpstreamFailure(ctx, entry, provider, execModel, auth, time.Since(startRetry), bootstrapErr)
						streamResult = emptyStreamResult(retryStream)
					} else {
						streamResult = retryStream
						buffered = retryBuffered
						closed = retryClosed
						bootstrapErr = nil
					}
				} else {
					warnLogUpstreamFailure(ctx, entry, provider, execModel, auth, time.Since(startStream), bootstrapErr)
				}
			} else {
				warnLogUpstreamFailure(ctx, entry, provider, execModel, auth, time.Since(startStream), bootstrapErr)
			}
			if hasUpstreamExecutionAttempt(bootstrapErr) {
				upstreamErr = newStreamBootstrapError(bootstrapErr, streamResult.Headers)
			}
		}
		bootstrapErr = m.retryRequestScopedError(ctx, auth, bootstrapErr, &ruleRetryBudget, func(retryCtx context.Context) error {
			discardStreamChunks(streamResult.Chunks)
			var retryErr error
			streamResult, buffered, closed, retryErr = retryStreamBootstrap(retryCtx, executor, auth, execReq, execOpts)
			streamResult = emptyStreamResult(streamResult)
			return retryErr
		})
		if hasUpstreamExecutionAttempt(bootstrapErr) {
			upstreamErr = newStreamBootstrapError(bootstrapErr, streamResult.Headers)
		}
		if errCancel := requestCancellation(ctx, bootstrapErr); errCancel != nil {
			discardStreamChunks(streamResult.Chunks)
			return nil, errCancel
		}
		if bootstrapErr != nil {
			action, okAction := matchRequestScopedErrorAction(auth, bootstrapErr, m.runtimeConfigSnapshot())
			if okAction || cliproxyexecutor.RequestRetriesDisabled(ctx) {
				rerr := resultErrorFromError(bootstrapErr)
				result := Result{AuthID: auth.ID, Provider: provider, Model: resultModel, RouteModel: routeModel, Success: false, Error: rerr, Options: execOpts}
				result.RetryAfter = retryAfterFromError(bootstrapErr)
				if isCredentialScopedError(bootstrapErr) {
					result.CredentialScope = true
				}
				applyRequestScopedActionToResult(action, okAction, &result)
				m.recordExecutionResult(ctx, result, auth, ephemeralResult)
				discardStreamChunks(streamResult.Chunks)
				if cliproxyexecutor.RequestRetriesDisabled(ctx) {
					terminal := newStreamBootstrapError(scopedGatewayError(auth, bootstrapErr, okAction && ruleRetryBudget.used > 0), streamResult.Headers)
					if allowScopedFailover(ctx, opts, bootstrapErr, action, okAction) {
						return nil, scopedStreamFailover{terminal}
					}
					return nil, terminal
				}
				if isRequestScopedStop(action, okAction) {
					return nil, wrapRequestStopError(bootstrapErr)
				}
				lastErr = bootstrapErr
				if result.CredentialScope {
					currentErr := newStreamBootstrapError(bootstrapErr, streamResult.Headers)
					return nil, preferredExecutionAttemptError(currentErr, upstreamErr)
				}
				continue
			}
			if isRequestInvalidError(bootstrapErr) {
				rerr := resultErrorFromError(bootstrapErr)
				result := Result{AuthID: auth.ID, Provider: provider, Model: resultModel, RouteModel: routeModel, Success: false, Error: rerr, Options: execOpts}
				result.RetryAfter = retryAfterFromError(bootstrapErr)
				if isCredentialScopedError(bootstrapErr) {
					result.CredentialScope = true
				}
				m.recordExecutionResult(ctx, result, auth, ephemeralResult)
				discardStreamChunks(streamResult.Chunks)
				return nil, bootstrapErr
			}
			if idx < len(execModels)-1 {
				rerr := resultErrorFromError(bootstrapErr)
				result := Result{AuthID: auth.ID, Provider: provider, Model: resultModel, RouteModel: routeModel, Success: false, Error: rerr, Options: execOpts}
				result.RetryAfter = retryAfterFromError(bootstrapErr)
				if isCredentialScopedError(bootstrapErr) {
					result.CredentialScope = true
				}
				m.recordExecutionResult(ctx, result, auth, ephemeralResult)
				discardStreamChunks(streamResult.Chunks)
				lastErr = bootstrapErr
				if result.CredentialScope {
					currentErr := newStreamBootstrapError(bootstrapErr, streamResult.Headers)
					return nil, preferredExecutionAttemptError(currentErr, upstreamErr)
				}
				continue
			}
			rerr := resultErrorFromError(bootstrapErr)
			result := Result{AuthID: auth.ID, Provider: provider, Model: resultModel, RouteModel: routeModel, Success: false, Error: rerr, Options: execOpts}
			result.RetryAfter = retryAfterFromError(bootstrapErr)
			if isCredentialScopedError(bootstrapErr) {
				result.CredentialScope = true
			}
			m.recordExecutionResult(ctx, result, auth, ephemeralResult)
			discardStreamChunks(streamResult.Chunks)
			currentErr := newStreamBootstrapError(bootstrapErr, streamResult.Headers)
			return nil, preferredExecutionAttemptError(currentErr, upstreamErr)
		}

		if closed && len(buffered) == 0 {
			emptyErr := markUpstreamExecutionAttemptFromContext(ctx, &Error{Code: "empty_stream", Message: "upstream stream closed before first payload", Retryable: true})
			currentErr := newStreamBootstrapError(emptyErr, streamResult.Headers)
			if hasUpstreamExecutionAttempt(emptyErr) {
				upstreamErr = currentErr
			}
			warnLogUpstreamFailure(ctx, entry, provider, execModel, auth, time.Since(startStream), emptyErr)
			result := Result{AuthID: auth.ID, Provider: provider, Model: resultModel, RouteModel: routeModel, Success: false, Error: resultErrorFromError(emptyErr), Options: execOpts}
			m.recordExecutionResult(ctx, result, auth, ephemeralResult)
			if idx < len(execModels)-1 && !cliproxyexecutor.RequestRetriesDisabled(ctx) {
				lastErr = emptyErr
				continue
			}
			return nil, preferredExecutionAttemptError(currentErr, upstreamErr)
		}

		remaining := streamResult.Chunks
		if closed {
			closedCh := make(chan cliproxyexecutor.StreamChunk)
			close(closedCh)
			remaining = closedCh
		}
		attemptAliasResult := resolveAttemptAliasResult(routing, auth, routeModel, execModel, aliasResult)
		wrapped := m.wrapStreamResult(ctx, auth.Clone(), provider, resultModel, routeModel, streamResult.Headers, buffered, remaining, attemptAliasResult, ephemeralResult, execOpts, onDone)
		handedOff = true
		return wrapped, nil
	}
	if lastErr == nil {
		lastErr = &Error{Code: "auth_not_found", Message: "no upstream model available"}
	}
	return nil, preferredExecutionAttemptError(lastErr, upstreamErr)
}
