package clientaccess

import (
	"context"
	"path/filepath"
	"testing"
)

func TestGroupCodexServiceTierPersistenceAndMembership(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "groups.sqlite")
	service, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	fast, err := service.CreateGroup(ctx, GroupCreate{Name: "fast", ForceFast: true})
	if err != nil {
		t.Fatal(err)
	}
	ultra, err := service.CreateGroup(ctx, GroupCreate{Name: "ultra", ForceUltrafast: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range []Group{fast, ultra} {
		if _, err := service.ReplaceGroupCredentialBindings(ctx, group.ID, GroupCredentialBindingBatch{AuthIndices: []string{"oauth", "provider"}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, index := range []string{"oauth", "provider"} {
		if got := service.ResolveCredentialServiceTier(index); got != "ultrafast" {
			t.Fatalf("%s tier=%s", index, got)
		}
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	service, err = New(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Error(err)
		}
	})
	if got := service.ResolveCredentialServiceTier("oauth"); got != "ultrafast" {
		t.Fatalf("lost stored setting: %s", got)
	}
	off := false
	if _, err := service.UpdateGroup(ctx, ultra.ID, GroupUpdate{Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	if got := service.ResolveCredentialServiceTier("oauth"); got != "priority" {
		t.Fatalf("disabled group still applies: %s", got)
	}
	if _, err := service.ReplaceGroupCredentialBindings(ctx, fast.ID, GroupCredentialBindingBatch{}); err != nil {
		t.Fatal(err)
	}
	if got := service.ResolveCredentialServiceTier("oauth"); got != "" {
		t.Fatalf("removed binding still applies: %s", got)
	}
	page, err := service.ListGroups(ctx, ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || !page.Items[0].ForceFast {
		t.Fatalf("list lost tier setting: %+v", page.Items)
	}
}
