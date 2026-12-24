package auth

import (
	"context"
	"net/http"
	"strings"
	"time"

	claudeauth "github.com/router-for-me/CLIProxyAPI/v8/internal/auth/claude"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/config"
)

// RefreshClaude applies the OAuth rotation and optional profile updates together.
func RefreshClaude(ctx context.Context, cfg *config.Config, auth *cliproxyauth.Auth, client *http.Client, exchange func(context.Context, *cliproxyauth.Auth, string) (*claudeauth.ClaudeTokenData, error)) (*cliproxyauth.Auth, error) {
	refreshToken := claudeauth.ReadMetadataString(&auth.Metadata, "refresh_token")
	if refreshToken == "" {
		refreshToken = claudeauth.ReadMetadataString(&auth.Metadata, "refreshToken")
	}
	if refreshToken == "" {
		return auth, nil
	}
	var td *claudeauth.ClaudeTokenData
	var err error
	if exchange != nil {
		td, err = exchange(ctx, auth, refreshToken)
	} else {
		td, err = NewClaudeGrantClient(cfg, auth.ProxyURL, client).RefreshTokensWithRetry(ctx, refreshToken, 3)
	}
	if err != nil {
		return nil, err
	}
	claudeauth.EnsureMetadataMap(&auth.Metadata)
	claudeauth.StoreMetadataValue(&auth.Metadata, "access_token", td.AccessToken)
	claudeauth.StoreMetadataString(&auth.Metadata, "refresh_token", td.RefreshToken)
	// Profile fields are optional when token rotation succeeds but the follow-up
	// profile lookup fails. Never erase the previously resolved credential identity.
	claudeauth.StoreMetadataString(&auth.Metadata, "email", td.Email)
	claudeauth.StoreMetadataString(&auth.Metadata, "account_uuid", td.AccountUUID)
	claudeauth.StoreMetadataString(&auth.Metadata, "organization_uuid", td.OrganizationUUID)
	claudeauth.StoreMetadataString(&auth.Metadata, "organization_name", td.OrganizationName)
	SyncClaudePlanMetadata(auth, td.OrganizationType, td.RateLimitTier, td.ProfileResolved)
	claudeauth.StoreMetadataValue(&auth.Metadata, "expired", td.Expire)
	claudeauth.StoreMetadataValue(&auth.Metadata, "type", "claude")
	claudeauth.StoreMetadataValue(&auth.Metadata, "last_refresh", time.Now().Format(time.RFC3339))
	return auth, nil
}

func SyncClaudePlanMetadata(auth *cliproxyauth.Auth, orgType, rateLimitTier string, authoritative bool) {
	if auth == nil {
		return
	}
	orgType = strings.TrimSpace(orgType)
	rateLimitTier = strings.TrimSpace(rateLimitTier)
	if authoritative {
		auth.MutateMetadata(func(metadata map[string]any) {
			if orgType != "" {
				metadata["organization_type"] = orgType
			} else {
				delete(metadata, "organization_type")
			}
			if rateLimitTier != "" {
				metadata["rate_limit_tier"] = rateLimitTier
			} else {
				delete(metadata, "rate_limit_tier")
			}
		})
		syncClaudePlanAttributes(auth, orgType, rateLimitTier, true, false)
		syncClaudeStoragePlanMetadata(auth, orgType, rateLimitTier, true, false)
		return
	}

	prevOrgType := strings.TrimSpace(auth.ReadMetadataString("organization_type"))
	clearStaleTier := orgType != "" && prevOrgType != "" && orgType != prevOrgType && rateLimitTier == ""
	auth.MutateMetadata(func(metadata map[string]any) {
		if orgType != "" {
			claudeauth.StoreMetadataStringIn(metadata, "organization_type", orgType)
		}
		if rateLimitTier != "" {
			claudeauth.StoreMetadataStringIn(metadata, "rate_limit_tier", rateLimitTier)
		} else if clearStaleTier {
			delete(metadata, "rate_limit_tier")
		}
	})
	syncClaudePlanAttributes(auth, orgType, rateLimitTier, false, clearStaleTier)
	syncClaudeStoragePlanMetadata(auth, orgType, rateLimitTier, false, clearStaleTier)
}

func syncClaudePlanAttributes(auth *cliproxyauth.Auth, orgType, rateLimitTier string, authoritative, clearStaleTier bool) {
	if len(auth.SnapshotAttributes()) == 0 {
		return
	}
	auth.MutateAttributes(func(attributes map[string]string) {
		if _, hasOrg := attributes["organization_type"]; hasOrg {
			if authoritative {
				if orgType != "" {
					attributes["organization_type"] = orgType
				} else {
					delete(attributes, "organization_type")
				}
			} else if orgType != "" {
				attributes["organization_type"] = orgType
			}
		}
		if _, hasTier := attributes["rate_limit_tier"]; hasTier {
			if authoritative {
				if rateLimitTier != "" {
					attributes["rate_limit_tier"] = rateLimitTier
				} else {
					delete(attributes, "rate_limit_tier")
				}
			} else if rateLimitTier != "" {
				attributes["rate_limit_tier"] = rateLimitTier
			} else if clearStaleTier {
				delete(attributes, "rate_limit_tier")
			}
		}
	})
}

func syncClaudeStoragePlanMetadata(auth *cliproxyauth.Auth, orgType, rateLimitTier string, authoritative, clearStaleTier bool) {
	if auth == nil {
		return
	}
	storage, ok := auth.Storage.(*claudeauth.ClaudeTokenStorage)
	if !ok || storage == nil {
		return
	}
	if !authoritative && orgType == "" && rateLimitTier == "" && !clearStaleTier {
		return
	}
	cloned := *storage
	if authoritative {
		cloned.OrganizationType = orgType
		cloned.RateLimitTier = rateLimitTier
	} else {
		if orgType != "" {
			cloned.OrganizationType = orgType
		}
		if rateLimitTier != "" {
			cloned.RateLimitTier = rateLimitTier
		} else if clearStaleTier {
			cloned.RateLimitTier = ""
		}
	}
	auth.Storage = &cloned
}

// NewClaudeGrantClient preserves the provider's OAuth transport unless the caller supplies a client.
func NewClaudeGrantClient(cfg *config.Config, proxy string, client *http.Client) *claudeauth.ClaudeAuth {
	svc := claudeauth.NewClaudeAuthWithProxyURL(cfg, proxy)
	if client != nil {
		svc.SetHTTPClient(client)
	}
	return svc
}

type ClaudeGrant = claudeauth.ClaudeTokenData
type ClaudePKCE = claudeauth.PKCECodes
