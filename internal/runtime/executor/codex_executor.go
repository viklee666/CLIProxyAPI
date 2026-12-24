package executor

import (
	"context"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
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

func (e *CodexExecutor) modelLevelCooling() bool {
	return e != nil && e.cfg != nil && e.cfg.Codex.ModelLevelCooling
}

// streamRetryMatcher enables bounded handshake buffering for explicit retries
// without enabling credential failover or replaying connection-bound turns.
func (e *CodexExecutor) streamRetryMatcher(ctx context.Context, auth *cliproxyauth.Auth) func(error) bool {
	if e == nil || auth == nil || cliproxyexecutor.RequestScopedRetriesDisabled(ctx) || cliproxyexecutor.RequiredUpstreamWebsocket(ctx) {
		return nil
	}
	return auth.StreamRetryMatcher(e.cfg)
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
