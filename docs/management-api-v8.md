# v8 Management API

The base path is `/v8/management`. Configuration endpoints follow the structure in
[config.example.yaml](../config.example.yaml); operational endpoints are grouped
by function. The existing `/v0/management` API remains supported. Its reference is
available in the [management API guide](https://help.router-for.me/management/api).

## Access

The v8 endpoints use the same management key and remote-access policy as v0.
Send `Authorization: Bearer <management-key>` or `X-Management-Key: <management-key>`.
OAuth callbacks validate a pending login state and do not require a management-key
header. Home mode disables local management endpoints for both versions.

Authenticated management responses include `X-CPA-SERVER-ID` when an identity
is available, including on v0 routes that use the management key. Cross-origin
clients can read the header. Authentication failures, CORS preflights, OAuth
callbacks without key authentication, and non-management routes do not expose it.

`GET /v8/management/server/server-id` returns the active server identity:

```json
{"server-id":"20fb88e4-73ab-44db-b5b5-4e7120ba3368"}
```

The endpoint and its header use the same authenticated request snapshot. The
identity is distinct from the Home node identifier: Home config updates do not
replace the local runtime identity.

## Configuration endpoints

All paths below are relative to `/v8/management`.

| Path | Methods | Description |
| --- | --- | --- |
| `/config` | GET, PUT, PATCH | Read, replace, or merge the complete configuration as JSON. |
| `/config.yaml` | GET, PUT | Read or replace the complete configuration as YAML. Pass `?raw=true` on GET to read the exact stored file bytes untouched. |
| `/config/<section>/<field>` | GET, PUT, PATCH, DELETE | Read or modify a section or field using its path in the v8 tree. |

GET renders the persisted configuration in the v8 layout without migrating the
file or adding omitted runtime defaults. Pass `raw=true` (or `raw=1`) to
`GET /config.yaml` to return the exact stored configuration file bytes without
v8 projection, migration, comment rewriting, or YAML re-encoding. Successful v8
configuration writes save the latest layout; reads and rejected writes leave the
file unchanged. Historical v8 paths and request bodies remain accepted as
aliases.

`server.server-id` is a nonzero, hyphenated UUID. Successful v8 writes trim and
lowercase an explicit UUID. If the resulting identity is missing, null, blank,
or invalid, the write saves a fresh UUIDv4. For example, deleting
`/config/server/server-id` rotates the identity, while an unrelated PATCH keeps
an existing valid ID. Include the current ID when using a full replacement if
clients should continue to see the same deployment. Successful writes return
`status`, `config-version`, and the saved `server-id`; the response header matches
the saved value. A read-only configuration without an explicit ID can show its
process-local ID in the read view without persisting it. Set an explicit UUID
if a read-only deployment needs the same ID across restarts.

Only the first YAML document supplies runtime settings. JSON and path writes
preserve the remaining documents byte-for-byte; YAML PUT replaces the complete
stream and preserves the trailing documents supplied in that request. Invalid
YAML in any document rejects the write without modifying the file.

Configuration GET responses and successful writes return a strong `ETag` for
the exact stored bytes. Use it as `If-Match` to guard against lost updates. A
stale conditional write returns `412 Precondition Failed`; an unconditional
write whose file snapshot changes during processing returns `409 Conflict`.
Re-read the configuration before retrying either response.

JSON writes accept the value directly, without a `{ "value": ... }` envelope.
PUT replaces its target. PATCH merges objects and replaces lists and scalars.
Scalar field updates retain existing comments; complete replacements use the submitted document.
DELETE removes a field. Paths identify mapping keys, not array indexes; replace
an entire list to change its entries. Optional per-key `null` overrides inherit
the corresponding group value. Legacy field names are rejected by v8 writes.

| Example path | Value or purpose |
| --- | --- |
| `/config/access/api-keys` | Client authentication keys, for example `["client-key"]`. |
| `/config/api-keys` | All upstream provider groups. |
| `/config/api-keys/codex` | Codex upstream groups. |
| `/config/client/codex/optimize-multi-agent-v2` | Boolean, default `false`; applies to Codex clients across OAuth and API-key routes. |
| `/config/observability/logs/debug` | A boolean, for example `true`. |
| `/config/routing/retry/request-retry` | A number, for example `0`. |
| `/config/plugins/configs/<id>` | A plugin configuration object. |

For example, `PATCH /v8/management/config` with this body disables additional
request retries while preserving other settings:

```json
{
  "routing": {
    "retry": {
      "request-retry": 0
    }
  }
}
```

JSON reads omit TURN usernames and credentials under
`oauth.providers.codex.live-media-relay.ice-servers`; YAML reads include them.
The Home-owned revision fields
`credentials.concurrency.lifecycle-config-revision`,
`credentials.concurrency.observation-barrier-revision`, and `plugins.auth-revision`
cannot be changed through these endpoints.

### Weighted routing with session affinity

Set `routing.strategy` to `weighted-round-robin` to use per-credential integer
`weight` values (default `1`, maximum `1000000`; non-positive values are excluded).
With `routing.session-affinity` enabled, sticky requests, parent inheritance,
Guardian selections, and LCP matches also consume weighted credits without moving
existing bindings. New or reselected sessions favor under-served credentials
within the same eligible credential set. For example, with weights `3:1`, four
sticky requests to the second credential can be compensated by twelve new
requests to the first when both remain eligible.

Different priority tiers, transport preferences, and retry/cooldown candidate
sets keep separate credits; returning to a set resumes its retained credits.
Pinned requests account against the eligible pool before pinning, within the
pinned credential's priority tier and transport class, even when session affinity
is disabled. Pinned and ordinary requests share the same weighted credits. A
lower-priority binding never shifts the request ratio among higher-priority credentials.

Settled credits are capped at ±32 times the eligible pool total, so request
ratios are approximate rather than guaranteed. While reservations are in flight,
committed balances can temporarily exceed the cap; their pending offsets remain
intact until the pool settles, including when the last reservation rolls back. Sticky requests still use their binding at
the cap, but stop adding compensation when their full credit delta cannot fit.
New sessions continue repaying debt and earning credit, so excessive sticky
traffic does not starve smaller-weight peers.

Credits are local to the CPA process and reset on restart, selector replacement,
or bounded pool-cache eviction. Concurrent selections see pending credit; local
selection/binding success confirms it, while failure releases it. In Home mode,
scheduling and credit accounting remain owned by Home. With matching CPA and Home
versions, retained WebSocket responses (including Codex duplex successors) report
`home_selection.reused` through usage so Home can charge later turns without
redispatching or acquiring another concurrency slot. The scheduling model is
carried separately from the upstream model. First-turn primary usage does not
charge again. Split additional-model billing records (such as image usage) carry
`home_selection.additional` and never add scheduling charges, even when they have
independent execution IDs. Each reused execution is charged once through primary
usage; redelivery of that execution ID is deduplicated.
Compensation arrives after completion and uses Home's current eligible
pool and API-key permissions, so it remains approximate. Old peers ignore the
optional metadata; missing usage cannot compensate a reused turn.

### Strict priority tiers and health-gated fallback

Routing compares every eligible provider credential and credential file in one descending priority order for the requested model. Provider and file credentials participate as peers after model aliases, model capabilities, client-group access, and ownership checks are resolved. An existing healthy, authorized session binding takes precedence over priority: adding or enabling a higher-priority provider/API-key or OAuth credential, changing priorities, or recovering a higher tier does not move that session while its affinity TTL remains valid. New sessions and necessary replacements use the highest eligible tier, with round-robin, fill-first, weighted round-robin, or adaptive routing operating inside that tier. Session reuse still respects model support, disabled states, credential availability, health, and configured concurrency limits.

Client-group binding priority defaults to zero, which inherits each credential's configured priority. A non-zero binding priority explicitly overrides it (including negative values). When multiple authorized groups match a credential, the highest matching binding priority is used; if that value is zero, the credential's own priority is retained. Group membership continues to control access independently of priority. For example, credentials with priorities 4, 3, and 2 assigned to a group with default bindings still route new sessions to priority 4 first. Administrative and all-groups keys use credential priorities without group overrides.

A lower tier becomes eligible when every eligible target in the preferred tier is unhealthy or has reached its configured concurrency limit. Health uses completed upstream results scoped by credential, requested model, and client-access partition. The sixth consecutive upstream failure demotes a target. A trailing 60-second error rate must exceed 60 percent across at least 10 completed samples before it demotes a target. Five consecutive failures and exactly 60 percent errors remain eligible. Busy targets below their positive concurrency limit remain eligible. A zero or omitted concurrency limit means unlimited. RPM saturation does not demote a tier. Busy and time-to-first-token observations alone do not demote a target.

The rolling error-rate window expires after 60 seconds without matching samples. Consecutive failures are tracked separately across idle periods and are cleared by a successful completed response, not by window expiration. A streak-triggered demotion isolates the target for 60 seconds before allowing a recovery probe; another failure isolates it again. Higher tiers become eligible again after recovery, without displacing healthy existing session bindings. Keys with the same authorized group set share health; different client-group partitions do not demote one another. Administrative keys evaluate aggregate target outcomes and the complete eligible target set without inheriting a group-specific priority override. Existing tenant ownership checks still apply.

An ordinary transient error can retry another authorized credential in the same tier, but neither a temporary cooldown nor running out of untried peers opens a lower tier. If no peer can serve the request, the upstream error is returned. Stored credentials (file, git, object store, or Postgres) that are explicitly unavailable because of authentication, quota, model support, or upstream capacity can be skipped immediately. The stored-credential sweep does not stop at `max-retry-credentials` and tries each identity at most once, apart from same-identity authentication repair. A confirmed quota rejection (for example, Codex `usage_limit_reached`) also allows the same request to select an authorized configured provider for the requested model, following normal priority and availability checks. Other failures do not expand the stored-credential sweep to configured providers. Selecting a configured provider still applies its own retry policy. Pinned credentials, disabled retries, and request-stop rules still apply.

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

This retries any upstream HTTP 401 response at most five times after the original attempt, one second apart, regardless of its error text. Each failed attempt counts once in the local credential's failure totals, recent history, error events and adaptive success-rate EWMA, even if a later attempt succeeds. Intermediate failures are not sent downstream and do not trigger cooldowns, disablement or session reassignment. A success returns normally. A nonmatching error immediately returns to normal error handling. After retries are exhausted, the final matching rule's existing action applies: `stop`, `stop-and-cooldown`, `continue`, or `continue-and-cooldown`. For credentials that permit failover, explicit continue actions exclude the failed identity for that request and permit trying other authorized credentials across priority tiers. Ordinary unmatched errors retain the strict-priority behavior described above.

Configured providers (`*-api-key` and `openai-compatibility`, including keyless endpoints) also honor these explicit same-credential retries. For example, `retry-count: 5` makes at most six upstream attempts. Setting only `retry-interval-seconds` leaves the default retry count at zero and does not enable retries. Configured providers keep ordinary credential/model failover, global and per-provider `request-retry`, executor retries, and handler bootstrap retries disabled; custom error rules enable only the same-credential retry loop.

The same retry handling covers generation, token counting, and stream startup. HTTP startup errors and errors before the first stream payload share one retry budget. Codex can retry a matching 502 on connection loss during the bounded handshake, including heartbeats and explicitly empty text or reasoning deltas. Nonempty output, the start of a tool call (even without arguments), or an unknown event ends that window, even if translation produces no visible payload. Once a stream emits a payload or commits an upstream operation, it cannot be replayed. Request cancellation interrupts the retry delay, and contexts that explicitly disable retries remain single-attempt.

## Comparison questions and scheduled chats

All comparison drawers share a browser-local question library. Saving an edit to a built-in prompt does not modify its shipped original; Reset removes the override. The original candy reference appears only with the unchanged prompt.

Use **Scheduled chats** on one OAuth credential or a batch of credentials. Select a common registered model, message, dates and times. The toolbar opens the full task list. Changing the default message affects future tasks only. Runs consume upstream quota. The server must be running with management enabled, but the browser need not stay open.

`GET /v8/management/requests/chat-schedules` returns `default_prompt` and `tasks`. POST to the same endpoint with `action: save` and a `plan` (include top-level `id` to edit), `action: default` with `default_prompt`, or `pause`, `resume`, `delete` with `id`. Example:

```json
{"action":"save","plan":{"auth_ids":["example.json"],"model":"example-model","prompt":"Hello","zone":"Asia/Shanghai","repeat":"weekly","weekdays":[1,3,5],"start":"2030-01-01","times":["08:30","18:00"]}}
```

`repeat` accepts `once` (one time), `daily`, `weekly` (Sunday = 0), `monthly`, `yearly`, or `dates` (an array of ISO dates in `dates`). Recurrence uses local wall times and an optional inclusive `end`. Missing dates and DST gaps are skipped. A repeated wall time fires once. Paused tasks skip occurrences. After downtime, pending runs coalesce to one per task. Each occurrence is recorded before sending; interrupted calls are not automatically replayed. Tasks use independent sessions, recheck eligibility at dispatch and never switch to a different credential.

Schedules, prompts and the latest status are stored locally under `<auth-dir>/.cpa/chat-schedules.state` (private file, no tokens or replies). Protect this directory and persist it across deployments. Use a single server per schedule file; this is not a distributed scheduler or a Home-mode service. Restart after changing the storage directory.

## Codex header cloaking

The visual configuration editor exposes **Codex header cloaking (global default)** under Header Defaults / Codex Header Defaults. It controls `codex.disable-codex-cloaking` with a positive UI switch: on writes `false`, off writes `true`. The legacy default remains enabled.

Each Codex provider editor and Codex auth-file field editor offers **Use global default / Enabled / Disabled**. Provider records persist the optional boolean `codex-cloaking`; OAuth auth files persist `codex_cloaking`. Explicit true or false takes precedence over the global default on HTTP/SSE and WebSocket requests. Omission inherits the global default; PATCH with null clears an override. Changing the global setting does not rewrite credential overrides. OAuth refresh preserves the policy.

`upstream.codex.cloak-non-codex-only` (legacy `codex.cloak-non-codex-only`) bypasses the inherited profile for recognized downstream Codex User-Agents, including `client.codex.extra-user-agents`. Explicit per-credential settings still win. The shared OAuth and API-key profile (`upstream.codex.header-defaults`, formerly `oauth.providers.codex.header-defaults` or `codex-header-defaults`) supports `user-agent`, `originator`, `version` and `beta-features`. When cloaking HTTP, SSE or WebSocket requests, explicit credential headers override shared values, which override built-in defaults. Use an application name such as `Codex Desktop` for Originator, not a full User-Agent. A blank version is derived from the effective UA (including multi-word products); empty beta features preserve client capabilities. WebSocket negotiation uses the supported `OpenAI-Beta` value. An existing WebSocket keeps its handshake headers until reconnect. Authentication, routing, turns, session data, SIWC and the separate fingerprint settings retain their own rules.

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
## Codex multi-agent configuration migration

`client.codex.optimize-multi-agent-v2` is the sole runtime setting. Loading older
YAML accepts `providers.codex.optimize-multi-agent-v2`,
`oauth.providers.codex.optimize-multi-agent-v2`, and the flat
`codex.optimize-multi-agent-v2` path. The client path always wins conflicts,
including explicit `false` or `null`. If it is absent, the historical OAuth path
wins over `providers`, which wins over the flat path.

These aliases now have client-wide semantics, not OAuth-only scope. Loading does
not rewrite legacy-only settings; normalization removes aliases conflicting with
the client path. A successful v8 write migrates the aliases while preserving their
comments. Historical API paths remain usable. Home configuration publishers
need matching client schema support before emitting the new path; older YAML
payloads remain readable.

## Operational endpoints

All paths below are relative to `/v8/management`. Request and response bodies
retain the corresponding business operation's fields.

| Path | Methods | Description |
| --- | --- | --- |
| `/config/upstream/<provider>` | GET, PUT, PATCH, DELETE | Manage shared provider settings. |
| `/server/server-id` | GET | Get the active deployment UUID. |
| `/server/latest-version` | GET | Get latest release information. |
| `/requests/api-call` | POST | Make an authenticated upstream call. |
| `/routing/cooldown/reset` | POST | Clear credential cooldown. |
| `/routing/session-affinity` | DELETE | Release session-affinity bindings for one `session_id` or one credential (`auth_index` / `name`). |
| `/routing/model-definitions/<channel>` | GET | Get model definitions. |
| `/observability/logs` | GET, DELETE | Read or clear application logs. |
| `/observability/logs/errors` | GET | List error-log files. |
| `/observability/logs/errors/<name>` | GET | Download an error-log file. |
| `/observability/logs/requests/<id>` | GET | Get a request log. |
| `/observability/usage/api-keys` | GET | Get API-key usage. |
| `/observability/usage/queue` | GET | Get queued usage events. |
| `/credentials` | GET, POST, DELETE | List, upload, or delete credential files. |
| `/credentials/models` | GET | Get credential models. |
| `/credentials/download` | GET | Download a credential file. |
| `/credentials/status` | PATCH | Change credential status. |
| `/credentials/fields` | PATCH | Change credential fields. |
| `/credentials/refresh` | POST | Refresh credentials. |
| `/credentials/verify` | POST | Run an operator-triggered, account-pinned inference verification using an isolated session and minimal 1-token prompt. |
| `/oauth/import?provider=vertex` | POST | Import a Vertex service account using a multipart `file` upload. |
| `/oauth/auth-url?provider=<provider>` | GET, POST | Start built-in or plugin OAuth (supports `name`/`auth_index` for targeted credential recovery and optional `verify` opt-in). |
| `/oauth/siwc/bind` | POST | Start SIWC binding to an existing file-backed Codex OAuth credential. |
| `/oauth/siwc/status` | GET | Read local SIWC credential status (`off`, `valid`, or `invalid`). |
| `/oauth/status?state=<state>` | GET | Get login status. |
| `/oauth/session?state=<state>` | DELETE | Cancel a login session. |
| `/oauth/callback` | GET, POST | Submit an OAuth callback. |
| `/plugins` | GET | List installed plugins (registered entries include runtime `priority`, `fused`, `artifact_sha256`, `runtime_generation`, and active `management_routes`; disabled or fused plugins advertise empty `management_routes`). |
| `/plugins/<id>` | DELETE | Delete a plugin. |
| `/plugin-routes/<id>/<subpath>` | GET, POST, PUT, PATCH, DELETE, HEAD | Atomically invoke a plugin-owned management route (`/v0/management/<subpath>`) using a dedicated prefix isolated from core `/v8/management/*`, `/v0/management/*`, and `<provider>-auth-url`; requires `X-CPA-Plugin-Generation` (per-process monotonic positive integer with random startup offset) and accepts optional `X-CPA-Plugin-SHA256` (64-char hex digest, recommended to verify binary identity across restarts). (`OPTIONS` is handled by global CORS preflight.) |
| `/plugins/store` | GET | List the plugin store (supports optional `?refresh=true` to bypass cached release checks). |
| `/plugins/store/<id>/install` | POST | Install or update a plugin. |
| `/plugins/<id>/quota` | GET, POST, DELETE | Read, fetch, or reset plugin quota. |

## Credential model aliases

`POST /credentials` and `PATCH /credentials/fields` accept `model_aliases` as an
array of objects or `null`. The canonical field takes precedence over the legacy
`model-aliases` spelling. For example, `[{"name":"upstream","alias":"public","force-mapping":true}]`
routes `public` to `upstream`. Use JSON booleans for `fork`, `force-mapping` and
`openapi`. Invalid types and nested alias patches are rejected before saving
the credential. Patching the field with `[]` or `null` clears the override.
Aliases in `models`, plugin defaults and global rules can still apply.

## OAuth

The login URL is shared by all providers. Set the required `provider` query
parameter to `claude`, `codex`, `antigravity`, `kimi`, `kimi-ai`, `xai`, `devin`,
`copilot`, `meta`, or a registered plugin provider ID. For example:

```http
GET /v8/management/oauth/auth-url?provider=codex
Authorization: Bearer <management-key>
```

Keep any provider-specific login parameters in the query string. To target recovery
at a specific existing credential, pass `name` (or `auth_index`) via query parameter
or POST JSON body; authenticating a different account will be rejected rather than
overwriting or clearing the target credential's recovery state. By default, post-login
inference verification is not executed automatically to avoid unexpected token
consumption; operators may explicitly opt in by passing `verify: true` (and optional
`verify_model`) when starting the targeted login, or trigger verification explicitly
after adoption via `POST /v8/management/credentials/verify` (`{"name":"<file>","model":"<optional-model>"}`).
The login response includes the authorization URL and a session `state` (plus `target_auth_id`
when targeted). Use that state for status queries and cancellation.

Callbacks accept `provider`, `state`, `code`, and `error` as GET query parameters
or POST JSON fields. POST also accepts `redirect_url` containing the complete
callback URL. If `provider` is omitted, it is inferred from the pending state;
an explicit provider must match that state. Poll until the status is `ok` or
`error`; `wait` means the login is still pending. Callback acceptance alone does
not mean credential exchange and persistence have completed.

Import uses `POST /v8/management/oauth/import?provider=vertex`. The `provider`
query parameter is required; Vertex is currently the supported import provider.

### Sign in with ChatGPT (SIWC) binding

SIWC is a second credential partition of an existing Codex credential, not a new
provider. This flow is available only in standalone CPA with local file-backed
Codex OAuth credentials. Home mode and non-file storage backends are not supported.

Start a binding with management authentication:

```http
POST /v8/management/oauth/siwc/bind
Authorization: Bearer <management-key>
Content-Type: application/json

{"name":"codex-example.json"}
```

`name` identifies an existing managed credential by its ID or file name; it is not
an arbitrary filesystem path. The credential must contain nonempty outer Codex
access and refresh tokens. A successful start returns:

```json
{
  "status": "ok",
  "url": "https://auth.openai.com/api/accounts/authorize?...",
  "state": "<random-state>",
  "flow": "siwc_bind",
  "expires_in": 300
}
```

Opening the returned URL starts authorization. Its redirect URI is fixed to
`http://127.0.0.1:1455/auth/callback`. This endpoint does not start a listener on
port 1455: for remote deployments, paste the complete URL from the browser address
bar, even if the loopback page cannot be reached, and submit it to the server:

```http
POST /v8/management/oauth/callback
Content-Type: application/json

{"provider":"codex","redirect_url":"http://127.0.0.1:1455/auth/callback?state=<state>&code=<code>&client_id=<issued-client-id>"}
```

The v8 callback also accepts `state`, `code`, and `client_id` directly as POST JSON
fields or GET query parameters. Initial SIWC binding requires the **issued**
`client_id` from the callback; the authorization URL's `dynamic_agent_client` is
not a substitute. When rebinding a credential that already stores an issued
`siwc.client_id`, the server reuses that registration on the authorization URL
(without `agent_name_hint`), accepts callbacks that omit `client_id` or return the
same `client_id`, and rejects callbacks with a different `client_id` without
exchanging tokens. Error callbacks can supply `error` instead of `code` and
`client_id`. Conflicting parameters are rejected. The target, PKCE verifier, device
ID, saved client ID, and redirect URI are retained on the server and cannot be
changed by a callback. Callback values are handed directly to the SIWC session
rather than written to legacy callback files. Neither callbacks nor status responses
return tokens.

Poll `GET /oauth/status?state=<state>` until `ok` or `error`. `wait` means binding
has not completed, including while tokens are being exchanged. Success means the
new `siwc` partition and `use_siwc=true` have been saved and published to the auth
manager. Other credential fields are retained. Rebinding explicitly replaces the
SIWC partition while reusing a valid existing device ID and issued client ID.

`DELETE /oauth/session?state=<state>` cancels a pending binding. Cancellation that
wins the commit gate prevents saving a late token response; cancellation after
commit returns `cancelled:false`. Duplicate callbacks and a second pending binding
for the same credential return `409`. Missing targets return `404`; ineligible
targets and incomplete callbacks return `400`. Deleting or replacing the target
through the v8 credential API invalidates its pending binding. An old server
returns `404` for the start endpoint; clients must not fall back to ordinary Codex
login. Sessions are process-local, expire after five minutes, and do not survive
restart; deployments with multiple independent instances require session affinity.

Query local SIWC status for a Codex credential with `GET /v8/management/oauth/siwc/status?name=<name>` (or `?auth_index=<auth_index>`). The endpoint reads local credentials and runtime rejection state without triggering refresh or upstream verification requests, and returns `{"status": "off" | "valid" | "invalid"}`.

For Codex entries, `GET /credentials` includes these non-secret summary fields:

| Field | Type | Meaning |
| --- | --- | --- |
| `siwc_bind_supported` | boolean | This credential is eligible for the binding flow. Missing means unsupported. |
| `use_siwc` | boolean | Requests are configured to use the nested SIWC credential. |
| `siwc_status` | string | Local SIWC status: `off`, `valid`, or `invalid`. |
| `siwc_bound` | boolean | SIWC access token, refresh token, and issued client ID are present; not a live validity check. |
| `siwc_expires_at` | optional RFC3339 string | Stored SIWC expiration, when available. |
| `access_token_expires_at` | optional RFC3339 string | Active access token expiration deadline, when available. |
| `next_refresh_after` | optional RFC3339 string | Next scheduled automatic refresh check, when in the future. |
| `requires_sign_in` | boolean | Automatic renewal failed with a terminal grant rejection and independent sign-in is required. |
| `renewal_state` | string | Renewal lifecycle state: `sign_in_required`, `expired_sign_in_required`, `retry_scheduled`, `awaiting_first_renewal`, or `renewal_verified`. |
| `recovery_stage` | string | Post-login runtime adoption and verification stage: `sign_in_required`, `quota_blocked`, `loaded`, `inference_verified`, or `renewal_verified`. |
| `adopted` | boolean | Whether the current credential version is loaded in the running auth manager. |
| `inference_verified` | boolean | Whether the current credential version has completed an inference response. |
| `renewal_verified` | boolean | Whether the current credential version has completed an automatic refresh cycle. |
| `refresh_error` | optional object | Sanitized last refresh failure (`code`, `message`, `http_status`) with no tokens, codes, or URLs. |
| `next_action` | optional string | Required operator recovery action (`sign_in` when `requires_sign_in` is true). |
| `recovery_hint` | optional string | Operator guidance explaining instance-scoped OAuth recovery when `requires_sign_in` is true. |
| `renewal_event` | optional object | Deduplicated structured event (`renewal_sign_in_required`) for terminal renewal failures. |

The v0 callback and credential-list contracts are unchanged. SIWC activation,
unbinding, and standalone SIWC credential creation are not separate management
operations in this release.

## Session affinity release

Release session-affinity bindings without restarting the server or interrupting
in-flight requests:

- Release one session:
  ```http
  DELETE /v8/management/routing/session-affinity?session_id=<session_id>
  Authorization: Bearer <management-key>
  ```
- Release every binding held by one credential (by `auth_index` or `name`):
  ```http
  DELETE /v8/management/routing/session-affinity?auth_index=<auth_index>
  Authorization: Bearer <management-key>
  ```
  ```http
  DELETE /v8/management/routing/session-affinity?name=<credential_name>
  Authorization: Bearer <management-key>
  ```

Parameter rules and response semantics:

- `session_id` and credential selectors (`auth_index` / `name`) are mutually
  exclusive. Passing neither or both returns `400 Bad Request`.
- In credential mode, an unknown credential returns `404 Not Found`.
- Releasing a session (or credential) with no active bindings is idempotent and
  returns `200 OK` with `"removed": 0`.
- When `routing.session-affinity` is disabled, the endpoint returns `200 OK`
  with `"active": false` and `"removed": 0` (credential lookup still validates
  that the target exists).
- Requests already in flight are unaffected and cannot restore a released
  binding; subsequent requests for released sessions re-select under current
  priorities.

## v0 compatibility

The `/v0/management` endpoints keep their original paths and payloads. In
particular, `GET /v0/management/config` does not add `server-id` to its JSON.
Existing contracts include
provider-specific OAuth login URLs, callbacks, status queries, and cancellation.
For example, `GET /v0/management/codex-auth-url` and
`GET /v8/management/oauth/auth-url?provider=codex` start the same login flow.

Legacy flat configuration endpoints such as `/debug`, `/request-retry`, and
`/codex-api-key` exist under `/v0/management` only.
`/v0/management/api-keys` continues to manage client authentication keys; the v8
equivalent is `/v8/management/config/access/api-keys`.

Legacy-only configuration files keep their layout until a successful v8
configuration write. When both layouts specify a field, the new field takes
precedence and its legacy equivalent is removed. V0 setters keep legacy-only
files in their original layout; existing v8 files are saved in the latest v8
layout. `PUT /v0/management/config.yaml` still replaces the complete file and
accepts legacy, new, or mixed layouts, normalizing v8 documents on save.

Plugin OAuth uses the shared v8 login endpoint. Other plugin-defined HTTP
extensions retain their declared `/v0/management` routes.
