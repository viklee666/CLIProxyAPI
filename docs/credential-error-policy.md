# Credential service tiers and error policies

Codex OAuth credentials and configured Codex API keys support independent `force_fast` / `force_ultrafast` flags (OAuth JSON) or `force-fast` / `force-ultrafast` flags (provider YAML). Fast sends `service_tier: priority`; Ultra Fast sends `service_tier: ultrafast`. Both override client input after request translation and payload configuration, for HTTP, streaming, compact, and WebSocket requests. When both apply, Ultra Fast wins. Actual tier availability and charges are determined by the upstream service.

Client groups expose `force_fast` and `force_ultrafast` through the group API and editor. An enabled group's settings apply to every assigned Codex credential, including administrator requests. A credential in several enabled groups uses the strongest enabled tier, combined with its own flags. Removing a binding or disabling a group removes that group's override. Group settings do not grant access to credentials.

All provider families and OAuth credentials expose separate **Custom cooldown status codes** and **Custom disable status codes** switches in their editors. Either switch can be enabled on its own. Turning a switch off preserves its code list and cooldown duration for later use. Both switches off explicitly suppress both policy actions; **Restore default error handling** removes the policy and restores the existing scheduler (or provider-policy inheritance for individual OpenAI-compatible keys).

Existing credentials without a policy retain the existing scheduler. Existing policies without enable flags retain their original behavior. An explicit policy of `{}` still uses both sets of defaults:

| Setting | Default |
| --- | --- |
| Cooldown status codes | 401, 404, 408, 429, 500, 502, 504, 520, 521, 522, 523, 524, 525, 526 |
| Cooldown duration | 600 seconds (10 minutes) |
| Automatic disable status codes | 503, 403, 402 |

Set `cooldown-enabled` and `disable-enabled` independently within `error-policy` (or OAuth `error_policy`). A `false` flag suppresses its action without clearing the saved list. Omitted or null flags retain the original list-based behavior. For example, `{"cooldown-enabled":true,"disable-enabled":false}` enables only cooldown with its default codes and duration; reversing the flags enables only automatic disabling. Both flags `false` suppress both actions, including legacy HTTP cooldown rules.

The code lists accept HTTP errors from 400 to 599. An omitted or null list uses its defaults. An explicit empty array disables that action. The disable list takes precedence when a code occurs in both lists. Unlisted HTTP errors do not trigger legacy cooldown rules when a custom policy is enabled. Non-HTTP transport and cancellation handling remain unchanged. Explicit custom policies override legacy HTTP cooldown classification, including request-scoped cooldown rules; they do not change request retry/stop decisions.

Cooldown applies to the whole credential. A concurrent successful request does not clear an active credential cooldown. The configured duration replaces upstream Retry-After for this policy; a later error does not shorten an already-active deadline. The existing disable-cooling override suppresses cooldowns, but does not suppress automatic disabling.

Disabled credentials remain disabled across configuration reloads and restarts. OAuth disabled state is saved with the credential; runtime state also persists in the cooldown state store, including for configured API keys. The AI Providers page lists automatically disabled credentials with a **Re-enable** action. OAuth credentials can also use their existing enable action. Tenant provider pages expose their own state and re-enable action. Disabling or changing an error policy does not reactivate an already-disabled credential.

Provider configuration example:

```yaml
codex-api-key:
  - api-key: example-key
    base-url: https://example.com/codex
    force-fast: true
    force-ultrafast: false
    error-policy:
      cooldown-enabled: true
      disable-enabled: false
      cooldown-status-codes: [429, 500, 502]
      cooldown-seconds: 600
      disable-status-codes: [503, 403, 402]
```

OAuth JSON uses the same nested policy field names:

```json
{
  "type": "codex",
  "force_fast": true,
  "force_ultrafast": false,
  "error_policy": {
    "cooldown-enabled": true,
    "disable-enabled": false,
    "cooldown-status-codes": [429, 500, 502],
    "cooldown-seconds": 600,
    "disable-status-codes": [503, 403, 402]
  }
}
```

Provider PATCH requests accept `error-policy: null` to restore legacy handling. OAuth field PATCH requests accept `error_policy: null`. OpenAI-compatible providers accept `error-policy` both at provider level and within individual `api-key-entries`; a non-null key policy overrides the provider policy, and a null key policy inherits it. Use two empty arrays to explicitly suppress both actions for one key.

Tenant provider `extra` supports `error_policy`, `force_fast`, and `force_ultrafast` using the same semantics. Tenant authorization still limits changes and runtime status visibility to the owner.

The administrative endpoints `GET /v0/management/credential-error-policy/disabled` and `PATCH /v0/management/credential-error-policy/reenable` list and reactivate automatically disabled credentials. The PATCH body is `{"id":"credential-id"}`. Tenant credentials are excluded from these endpoints and use the tenant provider API.

Cooldown can be cleared manually with **Unfreeze** on the OAuth credential card, the AI Providers cooling list, or the tenant provider row. This clears both credential-wide and per-model cooldowns, updates the scheduler and model registry, and persists the cleared state. It does not enable a disabled credential or change the error policy; a later matching error can start a new cooldown. Administrative clients use `GET /v0/management/credential-error-policy/cooling` and `POST /v0/management/credential-error-policy/unfreeze` with `{"auth_index":"credential-index"}`. Tenants use `POST /v0/tenant/providers/:id/unfreeze` with ownership checks.

When Home owns scheduling, downstream instances continue to defer cooldown and disable decisions to Home.
