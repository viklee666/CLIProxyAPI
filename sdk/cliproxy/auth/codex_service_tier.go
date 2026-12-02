package auth

import (
	"context"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
)

func (m *Manager) withCodexServiceTierResolver(ctx context.Context) context.Context {
	m.credentialGroupResolverMu.RLock()
	resolver, ok := m.credentialGroupResolver.(cliproxyexecutor.CodexServiceTierResolver)
	m.credentialGroupResolverMu.RUnlock()
	if ok {
		return cliproxyexecutor.WithCodexServiceTierResolver(ctx, resolver)
	}
	return ctx
}
