package auth

import "testing"

func TestCodexCloakingSurvivesCredentialRefresh(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		base := &Auth{ID: "codex", Metadata: map[string]any{"codex_cloaking": enabled, "access_token": "old"}}
		current := base.Clone()
		updated := base.Clone()
		delete(updated.Metadata, "codex_cloaking")
		updated.Metadata["access_token"] = "new"
		merged := MergeRefreshedAuth(base, current, updated)
		if merged.Metadata["codex_cloaking"] != enabled || merged.Metadata["access_token"] != "new" {
			t.Fatalf("refresh lost credential policy: %v", merged.Metadata)
		}
		// An in-flight refresh must not restore an override cleared by the user.
		delete(current.Metadata, "codex_cloaking")
		updated.Metadata["codex_cloaking"] = enabled
		merged = MergeRefreshedAuth(base, current, updated)
		if _, exists := merged.Metadata["codex_cloaking"]; exists {
			t.Fatal("refresh restored a cleared override")
		}
	}
}
