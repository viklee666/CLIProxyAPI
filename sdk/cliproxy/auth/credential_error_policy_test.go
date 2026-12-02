package auth

import (
	"context"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
)

func TestCredentialErrorPolicyActions(t *testing.T) {
	on, off := true, false
	for _, tc := range []struct {
		name       string
		policy     *config.CredentialErrorPolicy
		code       int
		disabled   bool
		seconds    int
		coolingOff bool
	}{
		{name: "only cooldown enabled", policy: &config.CredentialErrorPolicy{CooldownEnabled: &on, DisableEnabled: &off}, code: 429, seconds: 600},
		{name: "cooldown alone does not disable", policy: &config.CredentialErrorPolicy{CooldownEnabled: &on, DisableEnabled: &off}, code: 503},
		{name: "only disable enabled", policy: &config.CredentialErrorPolicy{CooldownEnabled: &off, DisableEnabled: &on}, code: 503, disabled: true},
		{name: "disable alone does not cool down", policy: &config.CredentialErrorPolicy{CooldownEnabled: &off, DisableEnabled: &on}, code: 429},
		{name: "both enabled", policy: &config.CredentialErrorPolicy{CooldownEnabled: &on, DisableEnabled: &on}, code: 429, seconds: 600},
		{name: "both off skips legacy cooldown", policy: &config.CredentialErrorPolicy{CooldownEnabled: &off, DisableEnabled: &off}, code: 429},
		{name: "both off skips default disable", policy: &config.CredentialErrorPolicy{CooldownEnabled: &off, DisableEnabled: &off}, code: 503},
		{name: "disabled action retains overlapping codes", policy: &config.CredentialErrorPolicy{CooldownEnabled: &on, DisableEnabled: &off, CooldownStatusCodes: []int{503}, DisableStatusCodes: []int{503}}, code: 503, seconds: 600},
		{name: "disabled cooldown ignores saved codes", policy: &config.CredentialErrorPolicy{CooldownEnabled: &off, DisableEnabled: &on, CooldownStatusCodes: []int{418}, DisableStatusCodes: []int{402}}, code: 418},
		{name: "enabled empty lists trigger nothing", policy: &config.CredentialErrorPolicy{CooldownEnabled: &on, DisableEnabled: &on, CooldownStatusCodes: []int{}, DisableStatusCodes: []int{}}, code: 503},
		{name: "default 503 disables", policy: &config.CredentialErrorPolicy{}, code: 503, disabled: true},
		{name: "default 403 disables", policy: &config.CredentialErrorPolicy{}, code: 403, disabled: true},
		{name: "default 402 disables", policy: &config.CredentialErrorPolicy{}, code: 402, disabled: true},
		{name: "default cooldown is ten minutes", policy: &config.CredentialErrorPolicy{}, code: 429, seconds: 600},
		{name: "custom request error cooldown", policy: &config.CredentialErrorPolicy{CooldownStatusCodes: []int{400}, DisableStatusCodes: []int{}}, code: 400, seconds: 600},
		{name: "custom duration", policy: &config.CredentialErrorPolicy{CooldownStatusCodes: []int{418}, CooldownSeconds: 75}, code: 418, seconds: 75},
		{name: "unlisted error stays available", policy: &config.CredentialErrorPolicy{CooldownStatusCodes: []int{429}, DisableStatusCodes: []int{}}, code: 500},
		{name: "clear both lists", policy: &config.CredentialErrorPolicy{CooldownStatusCodes: []int{}, DisableStatusCodes: []int{}}, code: 503},
		{name: "disable wins overlap", policy: &config.CredentialErrorPolicy{CooldownStatusCodes: []int{503}}, code: 503, disabled: true},
		{name: "move 503 to cooldown", policy: &config.CredentialErrorPolicy{CooldownStatusCodes: []int{503}, DisableStatusCodes: []int{}}, code: 503, seconds: 600},
		{name: "cooling override", policy: &config.CredentialErrorPolicy{}, code: 429, coolingOff: true},
		{name: "disable independent of cooling override", policy: &config.CredentialErrorPolicy{}, code: 503, disabled: true, coolingOff: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewManager(nil, &RoundRobinSelector{}, nil)
			a := &Auth{ID: "policy-auth", Provider: "codex", Status: StatusActive, Metadata: map[string]any{"error_policy": tc.policy, "disable_cooling": tc.coolingOff}}
			if _, err := m.Register(context.Background(), a); err != nil {
				t.Fatal(err)
			}
			before := time.Now()
			m.MarkResult(context.Background(), Result{AuthID: a.ID, Provider: a.Provider, Model: "one", Error: &Error{HTTPStatus: tc.code, Message: "upstream failure"}})
			after := time.Now()
			got, _ := m.GetByID(a.ID)
			if got.Disabled != tc.disabled {
				t.Fatalf("disabled=%v, want %v", got.Disabled, tc.disabled)
			}
			if tc.seconds > 0 {
				duration := time.Duration(tc.seconds) * time.Second
				if got.NextRetryAfter.Before(before.Add(duration)) || got.NextRetryAfter.After(after.Add(duration)) {
					t.Fatalf("unexpected deadline %v", got.NextRetryAfter)
				}
				if !got.Unavailable || got.Quota.Reason != "credential_quota" {
					t.Fatalf("not credential-wide: %+v", got)
				}
				m.MarkResult(context.Background(), Result{AuthID: a.ID, Provider: a.Provider, Model: "two", Success: true})
				retained, _ := m.GetByID(a.ID)
				if !retained.NextRetryAfter.Equal(got.NextRetryAfter) {
					t.Fatal("concurrent success cleared cooldown")
				}
			} else if !got.NextRetryAfter.IsZero() {
				t.Fatalf("unexpected cooldown: %v", got.NextRetryAfter)
			}
			if tc.disabled {
				m.MarkResult(context.Background(), Result{AuthID: a.ID, Provider: a.Provider, Model: "two", Success: true})
				got, _ = m.GetByID(a.ID)
				if !got.Disabled || got.Status != StatusDisabled {
					t.Fatal("concurrent success re-enabled credential")
				}
			}
		})
	}
}

func TestCredentialErrorPolicyOverridesLegacyRequestFaults(t *testing.T) {
	for _, neutral := range []bool{false, true} {
		m := NewManager(nil, nil, nil)
		auth := &Auth{ID: "request-policy", Provider: "codex", Status: StatusActive, Metadata: map[string]any{"error_policy": &config.CredentialErrorPolicy{DisableStatusCodes: []int{400}}}}
		if _, err := m.Register(context.Background(), auth); err != nil {
			t.Fatal(err)
		}
		result := Result{AuthID: auth.ID, Model: "model", Error: &Error{HTTPStatus: 400, Code: requestScopedErrorCode, Message: "invalid request"}}
		if neutral {
			m.recordAvailabilityNeutralResult(context.Background(), result)
		} else {
			m.MarkResult(context.Background(), result)
		}
		got, _ := m.GetByID(auth.ID)
		if !got.Disabled {
			t.Fatalf("explicit policy bypassed by legacy classification (neutral=%v)", neutral)
		}
	}
}

func TestCredentialErrorPolicyDisableSurvivesReloadAndRestart(t *testing.T) {
	ctx := context.Background()
	store := NewFileCooldownStateStore(t.TempDir())
	makeManager := func() *Manager { m := NewManager(nil, &RoundRobinSelector{}, nil); m.cooldownStore = store; return m }
	original := &Auth{ID: "config-policy-key", Provider: "codex", Status: StatusActive, Attributes: map[string]string{"source": "config:codex[test]", "api_key": "test"}, Metadata: map[string]any{"error_policy": &config.CredentialErrorPolicy{}}}
	m := makeManager()
	if _, err := m.Register(ctx, original.Clone()); err != nil {
		t.Fatal(err)
	}
	m.MarkResult(ctx, Result{AuthID: original.ID, Model: "model", Error: &Error{HTTPStatus: 503, Message: "unavailable"}})
	records, err := store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Status != "disabled" {
		t.Fatalf("disabled not persisted: %+v", records)
	}
	restored := makeManager()
	if _, err := restored.Register(ctx, original.Clone()); err != nil {
		t.Fatal(err)
	}
	if err := restored.RestoreCooldownStates(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := restored.Update(WithSkipPersist(ctx), original.Clone()); err != nil {
		t.Fatal(err)
	}
	got, _ := restored.GetByID(original.ID)
	if !got.Disabled {
		t.Fatal("reload reactivated automatically disabled credential")
	}
	got.Disabled = false
	got.Status = StatusActive
	got.Metadata["disabled"] = false
	if _, err := restored.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	records, err = store.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Fatalf("manual re-enable retained disabled record: %+v", records)
	}
	if err := restored.RestoreCooldownStates(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ = restored.GetByID(original.ID)
	if got.Disabled {
		t.Fatal("manual re-enable did not persist")
	}
}
