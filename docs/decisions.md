# Decisions providers

The `decisions-api-key` configuration and **Decisions** category in the AI providers page support three independent native protocols. Every protocol accepts a custom Base URL and configured model aliases.

| Protocol setting | Local endpoint | Question envelope | Default upstream | Authentication |
| --- | --- | --- | --- | --- |
| `openai` | `POST /v1/decisions` | `input`, `questions[]` | `https://api.openai.com/v1/decisions` | Bearer API key |
| `typesafe` | `POST /v1/systemone` | `state`, `questions{}` | `https://api.typesafe.ai/v1/systemone` | Bearer API key |
| `gemini` | `POST /v1beta/decisions` | `input`, `questions{}` | `https://generativelanguage.googleapis.com/v1beta/decisions` | `x-goog-api-key`; optional Bearer token |

These are native, non-streaming APIs. Responses and vendor fields are passed through as JSON. Requests are scheduled only among credentials configured for the selected protocol. A shared alias can therefore represent different upstream models on the three endpoints. Decisions credentials are excluded from chat, Responses, and generateContent scheduling.

## Configuration

```yaml
decisions-api-key:
  - name: OpenAI Decisions
    protocol: openai
    api-key: your-openai-key
    base-url: https://your-openai-gateway.example/v1
    models:
      - name: your-openai-decision-model
        alias: openai-decision

  - name: TypeSafe Jev
    protocol: typesafe
    api-key: your-typesafe-key
    base-url: https://your-typesafe-gateway.example/v1
    models:
      - name: jev-latest
        alias: jev-decision

  - name: Gemini Decisions
    protocol: gemini
    api-key: your-gemini-key
    auth-type: api-key
    base-url: https://your-gemini-gateway.example/v1beta
    models:
      - name: gemini-decision-1
        alias: gemini-decision
```

Configure one or more upstream model names, with optional client aliases. Select models available on your upstream account or gateway. The proxy does not infer decision capability from ordinary chat model names.

`base-url` may contain a service root, a versioned path, or the full native endpoint. A root URL such as `http://localhost:9000` receives `/v1/decisions`, `/v1/systemone`, or `/v1beta/decisions` as appropriate. A nonempty custom path receives only the operation name; for example `https://gateway.example/proxy/v1` becomes `https://gateway.example/proxy/v1/systemone`. Full endpoints are used directly. Query parameters are retained. Omit `base-url` to use the protocol's default upstream.

Entries also accept `prefix`, `priority`, `weight`, `proxy-url`, `headers`, `excluded-models`, `request-retry`, `request-scoped-errors`, `concurrency-limit`, `rpm-limit`, `disable-cooling`, and `error-policy`. Setting `excluded-models: ["*"]` disables a credential. Changes use the existing configuration reload and credential scheduling pipeline.

For Google Cloud, supply the full project/location Base URL, set `auth-type: bearer`, and place a current IAM access token in `api-key`:

```yaml
protocol: gemini
auth-type: bearer
api-key: your-current-google-cloud-access-token
base-url: https://aiplatform.googleapis.com/v1beta1/projects/PROJECT_ID/locations/global
models:
  - name: gemini-decision-2
    alias: cloud-decision
```

Google Cloud tokens are supplied by the operator and are not automatically refreshed. The proxy also accepts Gemini requests at `/v1beta1/decisions`, `/v1beta1/projects/:project/locations/:location/decisions`, and `/v1/projects/:project/locations/:location/decisions`. The configured credential Base URL determines the upstream project and location.

## Request examples

Use the proxy's client API key in `Authorization`; upstream credentials are selected from configuration.

OpenAI:

```http
POST /v1/decisions
Authorization: Bearer PROXY_CLIENT_KEY
Content-Type: application/json

{
  "model": "openai-decision",
  "input": "Please refund this duplicate charge.",
  "questions": [
    {
      "name": "refund",
      "type": "predicate",
      "instructions": "Is the customer requesting a refund?"
    }
  ]
}
```

TypeSafe / Jev:

```http
POST /v1/systemone
Authorization: Bearer PROXY_CLIENT_KEY
Content-Type: application/json

{
  "model": "jev-decision",
  "state": "Please refund this duplicate charge.",
  "questions": {
    "refund": {
      "type": "noul",
      "instructions": "Is the customer requesting a refund?"
    }
  }
}
```

Gemini:

```http
POST /v1beta/decisions
Authorization: Bearer PROXY_CLIENT_KEY
Content-Type: application/json

{
  "model": "gemini-decision",
  "input": "Please refund this duplicate charge.",
  "questions": {
    "refund": {
      "type": "noul",
      "instructions": "Is the customer requesting a refund?"
    }
  }
}
```

OpenAI supports `predicate`, `choice`, and `score`. Gemini supports `noul`, `choice`, and `score`. TypeSafe also accepts experimental `box` questions and `assets`. Configure any required TypeSafe experimental headers in the credential's `headers` field. JSON member order is preserved during System One forwarding, including nested state, question, and choice objects.

`stream` must be absent or `false`; it is removed before forwarding System One requests. Token counting and text generation benchmarks are not available for Decisions. The provider health check sends one small native decision request to the configured upstream model and can consume upstream usage.

## Management API

`/v0/management/decisions-api-key` supports `GET`, `POST`, `PUT`, `PATCH`, and `DELETE`, using the same management authentication as the other provider collections. `GET` supports the existing collection pagination parameters and returns each credential's `auth-index` and runtime status.

For a targeted update, prefer `match-auth-index` or use the API key, Base URL, and protocol together:

```json
{
  "match": "your-typesafe-key",
  "match-base-url": "https://your-typesafe-gateway.example/v1",
  "match-protocol": "typesafe",
  "value": {
    "priority": 5,
    "excluded-models": []
  }
}
```

Ambiguous matches are rejected. `DELETE` supports `auth-index`, `index`, or `api-key` with optional `base-url` and `protocol` query parameters.

## Local verification

The integration test in `sdk/cliproxy/service_decisions_test.go` uses an in-process local HTTP upstream for all three protocols. It exercises credential synthesis, model registration, executor registration, native handlers, alias resolution, protocol isolation, custom paths and query parameters, authentication, JSON member ordering, and response preservation. Executor tests cover usage reporting, Gemini API key authentication, and upstream failures. Configuration and management tests cover serialization, validation, persistence, and targeted CRUD operations. No vendor credentials or live vendor requests are needed.
