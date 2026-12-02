package executor

import "context"

type codexServiceTierResolverKey struct{}

type CodexServiceTierResolver interface {
	ResolveCredentialServiceTier(authIndex string) string
}

func WithCodexServiceTierResolver(ctx context.Context, resolver CodexServiceTierResolver) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, codexServiceTierResolverKey{}, resolver)
}

func CodexGroupServiceTier(ctx context.Context, authIndex string) string {
	if ctx != nil {
		if resolver, ok := ctx.Value(codexServiceTierResolverKey{}).(CodexServiceTierResolver); ok {
			return resolver.ResolveCredentialServiceTier(authIndex)
		}
	}
	return ""
}
