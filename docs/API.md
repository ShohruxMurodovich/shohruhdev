# API

Base path: `/api/v1`. The authoritative, always-current reference is the generated OpenAPI 3.1 spec:

- Interactive docs — http://localhost:8080/docs
- Raw spec — `apps/api/docs/swagger.json`

The spec is generated from source annotations by `make openapi` and committed. CI runs `make openapi-check`, which regenerates and fails on any diff — so the committed spec cannot drift from the code.

This document covers the conventions the spec can't express well.

---

## Response envelope

Every response — success or failure — uses one shape. Clients parse one thing.

**Success:**

```json
{
  "data": { "id": "01927f3c-...", "slug": "proctoring-uz", "title": "Proctoring.uz" },
  "meta": null
}
```

**Paginated:**

```json
{
  "data": [ … ],
  "meta": {
    "page": 1,
    "per_page": 20,
    "total": 47,
    "total_pages": 3,
    "has_next": true,
    "has_prev": false
  }
}
```

**Error:**

```json
{
  "error": {
    "code": "validation_failed",
    "message": "Request body failed validation",
    "details": [
      { "field": "email", "message": "must be a valid email address" }
    ]
  },
  "request_id": "01927f3c-8a1b-7c2d-9e4f-1a2b3c4d5e6f"
}
```

`request_id` is on every error and matches the `X-Request-ID` response header and the `request_id` field in the structured logs. Quote it in a bug report and the exact request is findable.

### Error codes

Domain errors map to HTTP status in exactly one place — `internal/transport/http/response`. Handlers return domain errors and never choose status codes, so the mapping stays consistent.

| Code | HTTP | Meaning |
|---|---|---|
| `validation_failed` | 400 | Body, query, or path failed validation |
| `unauthorized` | 401 | Missing, malformed, or expired access token |
| `token_expired` | 401 | Access token expired — refresh and retry |
| `forbidden` | 403 | Authenticated but lacks the required role |
| `not_found` | 404 | Resource does not exist, or is soft-deleted |
| `conflict` | 409 | Unique constraint violation, e.g. duplicate slug |
| `payload_too_large` | 413 | Body exceeded `API_BODY_LIMIT` |
| `rate_limited` | 429 | Bucket exhausted — see `Retry-After` |
| `internal_error` | 500 | Unexpected. Details are logged, never returned |
| `service_degraded` | 503 | An upstream dependency is unavailable |

`internal_error` never leaks an internal message to the client. The real error goes to the logs against the `request_id`.

---

## Authentication

Two tokens, deliberately asymmetric.

| | Access | Refresh |
|---|---|---|
| Lifetime | 15 min | 30 days |
| Transport | `Authorization: Bearer …` | `HttpOnly` cookie |
| Client storage | **In memory only** | Never readable by JS |
| Purpose | Authorize requests | Mint new access tokens |

The access token is never written to `localStorage` or `sessionStorage` — both are readable by any XSS payload. Holding it in a module-scoped variable means a page reload silently re-derives it from the refresh cookie instead.

### Refresh rotation with reuse detection

Each refresh consumes the presented token and issues a new one. If a token that has *already been consumed* is presented again, that means it leaked — the legitimate client and an attacker both hold it. The response is to **revoke the entire session family**, not just reject the request. The user is logged out on every device and has to re-authenticate, which is the correct outcome for a confirmed token compromise.

Revoked JTIs go into a Redis denylist for the remaining lifetime of the token, so a stolen access token can be killed before its 15 minutes elapse.

### Flow

```
POST /api/v1/auth/login          → { access_token }  + Set-Cookie: refresh_token
POST /api/v1/auth/refresh        → { access_token }  + Set-Cookie: refresh_token (rotated)
POST /api/v1/auth/logout         → 204, clears the cookie, revokes the family
GET  /api/v1/auth/me             → current user + roles
GET  /api/v1/auth/sessions       → active sessions for this user
DELETE /api/v1/auth/sessions/:id → revoke one session remotely
```

OAuth adds `GET /auth/oauth/{github,google}` (redirect) and `.../callback` (exchange), using authorization-code flow with PKCE.

Clients should treat a `401 token_expired` as "refresh once, then retry the original request" — and refresh exactly once even when several requests fail concurrently. `apps/web/src/lib/api-client.ts` implements this with a single-flight queue; without one, ten parallel 401s trigger ten refreshes and nine of them lose the rotation race.

---

## Conventions

**Pagination** — `?page=1&per_page=20`. `per_page` caps at 100. Cursor pagination is used only for the analytics event feed, where offsets over a partitioned table get expensive.

**Sorting** — `?sort=-created_at` (leading `-` for descending). Only allowlisted columns per resource; an unknown field is a `validation_failed`, not a silently ignored parameter.

**Filtering** — resource-specific, documented per endpoint in the spec. Free-text search is always `?q=`.

**Idempotency** — mutating admin endpoints accept `Idempotency-Key`. Replaying a key returns the original response rather than performing the write twice.

**Rate limits** — per-IP token buckets. Defaults are 120 req/min general, 10/min on auth, 5/hour on the contact form. Every response carries `X-RateLimit-Limit`, `X-RateLimit-Remaining`, and `X-RateLimit-Reset`.

---

## Resource groups

| Group | Public | Notes |
|---|---|---|
| `/health`, `/health/ready` | yes | Liveness and readiness. Readiness checks Postgres and Redis |
| `/metrics` | no | Prometheus scrape. Bound to the internal network only |
| `/auth/*` | mixed | See above |
| `/projects` | read | Write requires `editor`+ |
| `/blog`, `/blog/:slug/comments` | read | Comment POST is public but moderated; write requires `editor`+ |
| `/search` | read | Cross-resource full-text over projects and posts |
| `/profile/*` | read | Skills, experiences, timeline, education, certificates, testimonials |
| `/opensource/*` | read | GitHub proxy — repos, languages, contribution calendar |
| `/contact` | write | Rate-limited, spam-checked, persisted then emailed |
| `/media` | no | Presigned upload URLs; `editor`+ |
| `/analytics/collect` | write | Cookieless ingest, no PII, no auth |
| `/dashboard/*` | no | Admin aggregates; `admin` |
| `/users`, `/settings` | no | `admin` |

### Degraded responses

Endpoints backed by a third party return `200` with a degradation marker instead of `5xx` when the upstream is unavailable:

```json
{ "data": null, "meta": { "degraded": true, "reason": "github_unavailable" } }
```

This is why the contribution heatmap renders a skeleton rather than an error when `GITHUB_TOKEN` is unset — a missing optional integration is not a broken page.
