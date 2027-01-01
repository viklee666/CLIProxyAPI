package executor

import (
	"context"
	"net/http"

	"github.com/MoeForge/moego/ojson"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/runtime/executor/helps"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

// CodexExecutor is a stateless executor for Codex (OpenAI Responses API entrypoint).
// If api_key is unavailable on auth, it falls back to legacy via ClientAdapter.
type CodexExecutor struct {
	cfg *config.Config
}

func NewCodexExecutor(cfg *config.Config) *CodexExecutor { return &CodexExecutor{cfg: cfg} }

func (e *CodexExecutor) Identifier() string { return "codex" }

func (e *CodexExecutor) canRecoverHistory(ctx context.Context, auth *cliproxyauth.Auth, req cliproxyexecutor.Request, doc *ojson.Doc) bool {
	if !codexAuthUsesAPIKey(auth) || codexCompactionSummaryFromContext(ctx) {
		return false
	}
	key := e.resolveCodexConfig(auth)
	return key != nil && key.EncryptedHistoryRecovery && helps.CanRecoverCodexHistory(ctx, req.Payload, doc)
}

func (e *CodexExecutor) modelLevelCooling() bool {
	return e != nil && e.cfg != nil && e.cfg.Codex.ModelLevelCooling
}

// The optional interruption window extends the existing handshake buffer. No
// output can be replayed once that buffer is released, regardless of the reason.
type codexStreamBuffer struct {
	maxFrames, maxBytes int
	enabled, held       bool
}

func (e *CodexExecutor) streamRetryPolicy(ctx context.Context, auth *cliproxyauth.Auth) (func(error) bool, codexStreamBuffer) {
	window := codexStreamBuffer{maxFrames: codexBootstrapMaxBufferedFrames, maxBytes: codexBootstrapMaxBufferedBytes}
	if e == nil || auth == nil || cliproxyexecutor.RequestScopedRetriesDisabled(ctx) || cliproxyexecutor.RequiredUpstreamWebsocket(ctx) {
		return nil, window
	}
	match, enabled := auth.CodexStreamRetryPolicy(e.cfg)
	if enabled {
		window.enabled = true
		window.maxFrames = 32768
		window.maxBytes = 4 << 20
	}
	return match, window
}

func (w *codexStreamBuffer) hold(ctx context.Context, reason, event string, data []byte) bool {
	if reason == "" {
		return true
	}
	if !w.enabled {
		return false
	}
	// Client-side function calls are inert until delivered. Hosted tools and
	// unknown events may already have side effects, so release immediately.
	switch event {
	case "response.output_item.added", "response.output_item.done":
		switch ojson.GetBytesNoCopy(data, "item.type").String() {
		case "message", "reasoning", "function_call", "custom_tool_call":
		default:
			return false
		}
	case "response.output_text.delta", "response.output_text.done", "response.refusal.delta", "response.refusal.done",
		"response.content_part.added", "response.content_part.done", "response.output_text.annotation.added",
		"response.reasoning_text.delta", "response.reasoning_text.done", "response.reasoning_content_part.added", "response.reasoning_content_part.done",
		"response.reasoning_summary_text.delta", "response.reasoning_summary_text.done", "response.reasoning_summary_part.added", "response.reasoning_summary_part.done",
		"response.function_call_arguments.delta", "response.function_call_arguments.done", "response.custom_tool_call_input.delta", "response.custom_tool_call_input.done":
	default:
		return false
	}
	if !w.held {
		w.held = true
		cliproxyexecutor.NotifyBufferedStreamStart(ctx)
	}
	return true
}

func (w codexStreamBuffer) failure(err error) error {
	if w.held {
		return &cliproxyauth.BufferedStreamError{Err: err}
	}
	return err
}

func (w codexStreamBuffer) disconnect() error {
	if !w.held {
		return newCodexPreOutputError()
	}
	return w.failure(statusErr{code: http.StatusBadGateway, msg: codexUnavailableBody})
}

// streamBootstrapPolicy controls credential-pool and global overload probing.
func (e *CodexExecutor) streamBootstrapPolicy(auth *cliproxyauth.Auth) (enabled, credentialFile bool) {
	switch auth.AuthSourceKind() {
	case cliproxyauth.AuthSourceFile, cliproxyauth.AuthSourceGit, cliproxyauth.AuthSourceObjectStore, cliproxyauth.AuthSourcePostgres:
		credentialFile = true
	}
	return credentialFile || e != nil && e.cfg != nil && e.cfg.Codex.StreamBootstrapBuffering, credentialFile
}

// SupportsApplyPatch reports the actual executor contract, independent of its provider name.
func (e *CodexExecutor) SupportsApplyPatch() bool { return e != nil }
