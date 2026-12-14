package tenant

import (
	"context"
	"encoding/json"
	"testing"
)

func TestTurnGuardTenantProvider(t *testing.T) {
	service, owner := newSafetyService(t)
	ctx := context.Background()
	input := ProviderCreateInput{Channel: ChannelCodex, Name: "custom", APIKey: "test-key", BaseURL: "https://custom.example/v1", Extra: json.RawMessage(`{"turn_guard":{"enabled":true,"max-turns":10,"keep-recent-turns":3}}`)}
	provider, err := service.CreateProvider(ctx, owner.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want bool) {
		t.Helper()
		auths, err := service.SynthesizeAuths(ctx)
		if err != nil || len(auths) != 1 {
			t.Fatalf("auths=%d err=%v", len(auths), err)
		}
		if _, ok := auths[0].ReadMetadata("turn_guard"); ok != want {
			t.Fatalf("turn guard enabled=%v", ok)
		}
	}
	check(true)
	extra := json.RawMessage(`{"turn_guard":{"enabled":false,"max-turns":10}}`)
	if _, err := service.UpdateProvider(ctx, owner.ID, provider.ID, ProviderUpdateInput{Extra: &extra}); err != nil {
		t.Fatal(err)
	}
	check(false)
}
