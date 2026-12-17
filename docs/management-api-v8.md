# Fork management API and routing

The upstream integrations from November 23–24, 2026 have been reverted to the
pre-merge v7 baseline. The later fork features remain: request monitoring,
Pelican/Cockpit comparisons, health-gated priority routing, stored-credential
failover, and healthy session affinity across priority changes.

Only the fork comparison API retains its `/v8/management/requests/pelican` address
(GET and POST). This does not restore the upstream v8 configuration schema,
SIWC binding, or duplex WebSocket implementation. Existing configuration,
credential-file import/paste, and other management operations use the pre-merge
contracts under `/v0/management`.

Management requests require `Authorization: Bearer <management-key>` or
`X-Management-Key: <management-key>` and follow the configured remote-access policy.

## Strict priority tiers and health-gated fallback

Routing compares every eligible provider credential and credential file in one descending priority order for the requested model. Provider and file credentials participate as peers after model aliases, model capabilities, client-group access, and ownership checks are resolved. An existing healthy, authorized session binding takes precedence over priority: adding or enabling a higher-priority provider/API-key or OAuth credential, changing priorities, or recovering a higher tier does not move that session while its affinity TTL remains valid. New sessions and necessary replacements use the highest eligible tier, with round-robin, fill-first, weighted round-robin, or adaptive routing operating inside that tier. Session reuse still respects model support, disabled states, credential availability, health, and configured concurrency limits.

Client-group binding priority defaults to zero, which inherits each credential's configured priority. A non-zero binding priority explicitly overrides it (including negative values). When multiple authorized groups match a credential, the highest matching binding priority is used; if that value is zero, the credential's own priority is retained. Group membership continues to control access independently of priority. For example, credentials with priorities 4, 3, and 2 assigned to a group with default bindings still route new sessions to priority 4 first. Administrative and all-groups keys use credential priorities without group overrides.

A lower tier becomes eligible when every eligible target in the preferred tier is unhealthy or has reached its configured concurrency limit. Health uses completed upstream results scoped by credential, requested model, and client-access partition. The sixth consecutive upstream failure demotes a target. A trailing 60-second error rate must exceed 60 percent across at least 10 completed samples before it demotes a target. Five consecutive failures and exactly 60 percent errors remain eligible. Busy targets below their positive concurrency limit remain eligible. A zero or omitted concurrency limit means unlimited. RPM saturation does not demote a tier. Busy and time-to-first-token observations alone do not demote a target.

The rolling error-rate window expires after 60 seconds without matching samples. Consecutive failures are tracked separately across idle periods and are cleared by a successful completed response, not by window expiration. A streak-triggered demotion isolates the target for 60 seconds before allowing a recovery probe; another failure isolates it again. Higher tiers become eligible again after recovery, without displacing healthy existing session bindings. Keys with the same authorized group set share health; different client-group partitions do not demote one another. Administrative keys evaluate aggregate target outcomes and the complete eligible target set without inheriting a group-specific priority override. Existing tenant ownership checks still apply.

An ordinary transient error can retry another authorized credential in the same tier, but neither a temporary cooldown nor running out of untried peers opens a lower tier. If no peer can serve the request, the upstream error is returned. Stored credentials (file, git, object store, or Postgres) that are explicitly unavailable because of authentication, quota, model support, or upstream capacity can be skipped immediately. The stored-credential sweep does not stop at `max-retry-credentials` and tries each identity at most once, apart from same-identity authentication repair. Configured provider entries do not join this sweep. Pinned credentials, disabled retries, and request-stop rules still apply.

HTTP 499 and client context cancellation stop the request without retrying another credential. They count as neither a credential success nor a failure and do not change credential health, cooldown, or session affinity.

Codex stored credentials automatically withhold bounded stream bootstrap events so quota, rate-limit, and overload errors before semantic output can trigger internal failover. Once content or a tool operation is accepted, execution cannot be replayed, even if translation emits no downstream bytes for that event. An error after that boundary is returned in-stream rather than duplicating generation. Configured provider keys retain the explicit bootstrap-buffering setting.

## Custom upstream error handling

All AI provider editors expose `request-scoped-errors`, including Codex, Claude, Gemini, Interactions, Vertex, xAI, Meta, and OpenAI-compatible providers. OAuth provider defaults use `oauth-request-scoped-errors`; credential metadata overrides still take precedence.

Each rule matches an HTTP status. Body substrings (`match`) and regular expressions (`match-regexr`) are optional: when both are omitted, empty, or contain only blank entries, the status code alone matches, even if the upstream response body is empty. If either contains a nonblank entry, at least one substring or regex must also match. Rules are evaluated in order, so place more specific body rules before a general status-only rule. Optional `retry-count` specifies additional attempts on the same credential (default `0`), and `retry-interval-seconds` specifies the delay between attempts (default `0`). For example:

```yaml
request-scoped-errors:
  - status: 401
    retry-count: 5
    retry-interval-seconds: 1
    action: stop
```

This retries any upstream HTTP 401 response at most five times after the original attempt, one second apart, regardless of its error text. Intermediate matched failures are kept internal and do not change credential health or cooldown state. A success returns normally. A nonmatching error immediately returns to normal error handling. After retries are exhausted, the final matching rule's existing action applies: `stop`, `stop-and-cooldown`, `continue`, or `continue-and-cooldown`. For credentials that permit failover, explicit continue actions exclude the failed identity for that request and permit trying other authorized credentials across priority tiers. Ordinary unmatched errors retain the strict-priority behavior described above.

Configured providers (`*-api-key` and `openai-compatibility`, including keyless endpoints) also honor these explicit same-credential retries. For example, `retry-count: 5` makes at most six upstream attempts. Setting only `retry-interval-seconds` leaves the default retry count at zero and does not enable retries. Configured providers keep ordinary credential/model failover, global and per-provider `request-retry`, executor retries, and handler bootstrap retries disabled; custom error rules enable only the same-credential retry loop.

The same retry handling covers generation, token counting, and stream startup. HTTP startup errors and errors before the first stream payload share one retry budget. Once a stream emits a payload or commits an upstream operation, it cannot be replayed. Request cancellation interrupts the retry delay, and contexts that explicitly disable retries remain single-attempt.

## Codex header cloaking

The visual configuration editor exposes **Codex header cloaking (global default)** under Header Defaults / Codex Header Defaults. It controls `codex.disable-codex-cloaking` with a positive UI switch: on writes `false`, off writes `true`. The legacy default remains enabled.

Each Codex provider editor and Codex auth-file field editor offers **Use global default / Enabled / Disabled**. Provider records persist the optional boolean `codex-cloaking`; OAuth auth files persist `codex_cloaking`. Explicit true or false takes precedence over the global default on HTTP/SSE and WebSocket requests. Omission inherits the global default; PATCH with null clears an override. Changing the global setting does not rewrite credential overrides. OAuth refresh preserves the policy.

To cloak only selected upstreams, disable the global default and enable cloaking on the desired Codex providers or OAuth credentials. Cloaking forces the built-in Codex `User-Agent` and `Originator` after custom credential headers. Disabling it removes that forced override; normal header defaults still apply. `codex-header-defaults` remains restricted to OAuth credentials, and its User-Agent is overridden when cloaking is enabled. Existing established WebSocket connections keep their handshake headers until a new connection is made.

## Codex fingerprint convergence

The visual configuration editor exposes **Codex fingerprint convergence** and a strength selector under **Network Configuration → Header Defaults → Codex Header Defaults**. The switch is off by default. Enabling it selects `session`; disabling it writes `off`. The same setting is available in YAML and through the existing authenticated configuration YAML API:

```yaml
codex:
  fingerprint-mode: session # off | device | session | full
```

This follows the opt-in device/session convergence behavior in [Sub2API](https://github.com/Wei-Shaw/sub2api/blob/3e3708377f131b084439f51fdeb435138b076a9d/backend/internal/service/openai_codex_fingerprint.go). It applies globally to Codex OAuth Responses requests, including HTTP/SSE, compact, WebSocket, and images routed through Responses. It does not change API-key providers, Agent Identity, OAuth login/refresh, direct image endpoints, or live media.

| Mode | Outbound identity |
| --- | --- |
| `off` (default) | Keep existing behavior, including any separately enabled identity-confuse policy. Missing, empty, or unknown values also mean off. |
| `device` | One stable installation ID per account; preserve session, thread and cache identities. |
| `session` | One installation/session per account; derive a stable thread from the original client session (with body session/cache fallback). |
| `full` | One installation/session/thread per account. |

Headers and `client_metadata`, including embedded `x-codex-turn-metadata` JSON strings, are rewritten together. Session/full use one fresh turn UUID per request and consistent thread/window fields. An explicit `prompt_cache_key` remains unchanged unless it exactly matches the original `client_metadata.session_id`, which identifies the native session-derived default. Custom cache scopes are not collapsed. Empty metadata is populated only when convergence is enabled; unrelated prompts, tool schemas, and metadata fields are preserved.

CPA derives stable IDs from the OAuth `account_id` (or `chatgpt_account_id`), falling back to the stable credential ID when no account identity exists. Unlike Sub2API's stored random seed, this does not require adding or persisting a new secret in auth files. Duplicate credentials for a known account converge identically and refreshing tokens does not rotate IDs. An existing credential `device_id` is used for installation identity if present. Derivation inputs are not sent upstream.

Convergence takes precedence over identity-confuse for eligible OAuth requests, independently of routing strategy. It does **not** override the separate UA/Originator cloaking policy. It runs after custom provider/model headers so those cannot accidentally restore conflicting session IDs. All changes are request-local: downstream session IDs, authorization, credential routing, replay-cache scopes, and WebSocket ownership remain independent. Full convergence changes the identity visible upstream; it does not merge conversation contents inside CPA.

Saving uses normal configuration hot reload. An established WebSocket retains its original handshake headers until it reconnects; reconnect active clients after changing modes. There is no guarantee about upstream risk decisions, quotas, or model quality. Sub2API also notes reports of reduced quotas on some accounts after enabling convergence; evaluate the effect for your accounts rather than enabling it silently for everyone.

## Pelican generation comparison

`GET` and `POST /v8/management/requests/pelican` require management authentication. The manager extension forwards only this explicit v8 path using its saved CPA management key. `GET` resolves one exact runtime target and returns its `auth_id`, `auth_index`, `name`, and published `models`. For configured providers, supply `provider_kind` and the zero-based `config_index`; OpenAI-compatible key entries also use `key_index`. Supported kinds are `gemini`, `interactions`, `codex`, `claude`, `vertex`, `openai`, `xai`, and `meta`. Credential discovery accepts `auth_id` or the file `name` and `auth_index`.

```json
{"auth_id":"exact-runtime-identity","model":"configured-model-alias","prompt":"Create an animated inline SVG of a pelican riding a bicycle.","effort":"high"}
```

Prefer the discovered `auth_id` for generation. Any accompanying `name` or `auth_index` must match that identity. Name/index-only requests must resolve uniquely; ambiguous targets are rejected rather than choosing a different configuration with the same key. `model` and `prompt` are required. Optional `effort` defaults to `medium` and accepts `low`, `medium`, `high`, or `xhigh`. The request body is limited to 128 KiB, the prompt to 100,000 bytes, and the model to 512 bytes. Disabled or sign-in-required targets are rejected.

The normal executor pipeline performs model translation, credential refresh, proxy handling, and final user payload rules. Each generation uses an isolated session and a pinned local runtime identity, including when Home routing is enabled. Ordinary retries and credential failover are disabled, while a recoverable OAuth 401 may refresh and retry the same identity. Disconnecting or cancelling cancels the generation. Calls consume the selected account's upstream quota.

Success returns `auth_id`, `auth_index`, `name`, the response `model`, complete `answer`, `duration_ms`, and `usage`. Empty, incomplete, truncated, or tool-only responses are failures. Upstream authentication failures return HTTP 502 with `upstream_status`, rather than invalidating the operator's management login. Management authentication failures still return HTTP 401.

The UI supports individual targets, multiple selection, and selecting all matching targets. The pelican animation, candy reasoning question, and custom-prompt modes follow [Cockpit Tools](https://github.com/jlcodes99/cockpit-tools/tree/d4b7de6697efc4bc251962e56d71ff6ffa05e956/src/components/codex/pelican). Preset questions are identical across targets; the candy reference is displayed only in the UI and is never appended to a generation request. Custom prompts can request other subjects or plain-text tasks. Complete generated HTML is previewed in an opaque-origin sandbox with inline scripts allowed for animation, but without same-origin privileges or external network access; the unmodified answer remains available as escaped source. These tasks support manual comparison, not a calibrated IQ score or a guaranteed-quality benchmark.

