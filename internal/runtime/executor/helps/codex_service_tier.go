package helps

import (
	"context"

	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v7/sdk/cliproxy/executor"
	"github.com/tidwall/sjson"
)

// ApplyCodexForcedServiceTier runs after translation and payload rules for every transport.
func ApplyCodexForcedServiceTier(ctx context.Context, body []byte, auth *cliproxyauth.Auth) []byte {
	if auth == nil {
		return body
	}
	tier := cliproxyexecutor.CodexGroupServiceTier(ctx, auth.Index)
	fast, _ := auth.Metadata["force_fast"].(bool)
	ultrafast, _ := auth.Metadata["force_ultrafast"].(bool)
	if ultrafast {
		tier = "ultrafast"
	} else if fast && tier != "ultrafast" {
		tier = "priority"
	}
	if tier != "priority" && tier != "ultrafast" {
		return body
	}
	updated, errSet := sjson.SetBytes(body, "service_tier", tier)
	if errSet != nil {
		return body
	}
	return updated
}
