package helps

import (
	"context"

	"github.com/MoeForge/moego/ojson"
	cliproxyauth "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/auth"
	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

func ApplyCodexForcedServiceTierDoc(ctx context.Context, doc *ojson.Doc, auth *cliproxyauth.Auth) bool {
	if auth == nil || doc == nil {
		return false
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
		return false
	}
	return doc.Set("service_tier", tier) == nil
}

// ApplyCodexForcedServiceTier runs after translation and payload rules for every transport.
func ApplyCodexForcedServiceTier(ctx context.Context, body []byte, auth *cliproxyauth.Auth) []byte {
	doc := ojson.NewDoc(body)
	if !ApplyCodexForcedServiceTierDoc(ctx, doc, auth) {
		return body
	}
	return doc.Bytes()
}
