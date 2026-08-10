# Architecture

## Contents

- [Layer contract](#layer-contract)
- [Design system](#design-system)
- [Data model](#data-model)
- [Caching](#caching)
- [Real-time](#real-time)
- [Observability](#observability)

---

## Layer contract

The API follows Clean Architecture with the dependency rule enforced mechanically rather than by convention.

```
transport ──▶ usecase ──▶ domain ◀── adapter
   (http)     (services)  (entities)  (postgres, redis, minio, smtp, github)
```

| Layer | Owns | May import |
|---|---|---|
| `domain` | Entities, value objects, sentinel errors, port interfaces | `github.com/google/uuid` — nothing else |
| `usecase` | Orchestration, business rules, transaction boundaries | `domain` |
| `adapter` | Port implementations: repositories, cache, storage, mail, external APIs | `domain` (+ its own drivers) |
| `transport` | HTTP routing, DTO mapping, middleware, error translation | `domain`, `usecase` |
| `platform` | Cross-cutting infra: logging, tracing, metrics, DB/Redis clients, validation | anything |

**Enforced by `depguard`** in `.golangci.yml`. A `domain` file that imports GORM fails CI. This matters because the boundary is worthless if one import sneaks through — and it always does, eventually, without a machine checking.

### Why two struct sets

`domain.Project` is pure. `adapter/repo/postgres/model.Project` carries `gorm.DeletedAt`, association tags, and column overrides. A mapper converts between them.

This is real boilerplate and it buys two things: GORM can't dictate the shape of business entities, and there is exactly one place where `pq.StringArray ↔ []string` and enum conversions happen. The alternative — one struct with GORM tags used everywhere — inverts the dependency rule and leaks persistence concerns into HTTP responses.

### Dependency injection

Manual constructor wiring in `internal/container`. Not `wire`, not `fx`.

For a service this size, code generation buys nothing: the graph is readable top-to-bottom, and — the part that actually matters — **shutdown order is explicit**. Graceful drain needs the HTTP server stopped before the DB pool closes, and that ordering is much easier to get right and review when it's a plain function.

---

## Design system

### The `#006295` problem

The brand accent is `oklch(0.4750 0.1120 241.67)`. The maximum in-gamut chroma at that lightness and hue is `0.1126` — **the color sits on the sRGB gamut wall at 99.5% of available saturation.** It cannot be made more vivid on a dark background by saturating it. Only by lightening it, which changes the color.

Measured against the dark background:

| Pair | Ratio | |
|---|---|---|
| `#006295` as text on bg | **3.08:1** | ✗ fails 4.5:1 (text); scrapes past 3:1 (non-text, SC 1.4.11) |
| `#006295` on card | 2.82:1 | ✗ fails both |
| **white on `#006295` fill** | **6.60:1** | ✓ AA |

The disagreement between the first two rows is the finding. The colour sits so
close to the 3:1 line that whether it passes depends on which surface it is on —
a focus ring in it would be legal on the page and illegal on a card, which is not
a distinction any component can be trusted to make.

> These figures read 2.98 and "fails both" until Phase 4, when the playground's
> colour tool was built and its tests — which check the conversions against
> culori — measured them properly. `theme.css` had 3.00; the real value is 3.08.
> The conclusion was unaffected, but a doc that states a ratio should state the
> right one.

### The fix: three accent roles

Shipping one `--primary` cannot work. Instead:

| Role | Token | Value | Used for | Measured |
|---|---|---|---|---|
| Brand seal — **fill only** | `--brand` | `#006295` | solid buttons, chart fills, badges, favicon, `theme_color` — always with white ink on top | white-on **6.60:1** ✓ |
| Accent **foreground** | `--brand-fg` | `#4EA4DD` | accent links, icons, active nav, KPI numbers | **7.20:1** ✓ AAA |
| Interactive **edge** | `--ring` | `#2285C0` | focus rings, active borders, selected outlines | **4.86:1** ✓ (needs 3.0) |

The brand hex is preserved exactly and stays highly visible — as a fill, which is how Vercel and Linear actually use brand color on dark. Light mode inverts: `#006295` becomes both the text color (6.60:1 on white) and the fill.

### Two more measured guardrails

- **`--border` and `--border-control` are different tokens.** The decorative border is 1.33:1, which is legal for pure separators but **illegal for input outlines and control boundaries** under SC 1.4.11. Functional borders use `#5E6469` (3.30:1). Most dark design systems conflate these and fail.
- **`danger-500` (`#F05653`) is a text color.** White on it is 3.41:1, so it must never be a fill under white ink. Solid destructive buttons use `danger-600`.

### Why this can't drift

`apps/web/tests/contrast.test.ts` parses `theme.css` and asserts every documented ratio. Changing a token to something that fails WCAG fails CI. The test was written before the first component for exactly this reason.

### Tailwind v4 specifics

Three things that fail silently if you get them wrong:

1. The semantic token bridge **must** be `@theme inline`. Plain `@theme` snapshots `var()` values at build time, which quietly breaks every dark-mode override.
2. `dark:` defaults to `prefers-color-scheme` in v4. The class strategy requires `@custom-variant dark (&:is(.dark *))`.
3. shadcn's `--accent` is a *hover surface*, not a brand color. It stays neutral; the brand lives in a separate `--brand*` family. Reassigning `--accent` turns every shadcn component blue.

---

## Data model

19 tables in PostgreSQL 17. Six goose migrations.

### Cross-cutting decisions

**UUIDv7 primary keys, generated in the application.** Time-ordered, so B-tree inserts land at the right edge of the index instead of scattering across it the way v4 does. The `gen_random_uuid()` column default is kept only as a safety net for rows created outside the app.

**Soft deletes are selective.** `deleted_at` exists on `users`, `projects`, `blog_posts`, `comments`, `media`, `messages` — content a human might want back. It does *not* exist on `sessions` (they expire), `analytics` (append-only, dropped by partition), or `roles` / `categories` / `blog_tags` / `settings` (referential integrity matters more than undo).

Blanket soft-delete is a common and expensive mistake: it silently poisons every unique index and every aggregate query in the system.

**Enums vs lookup tables** splits on who changes the value:

- Native `ENUM` for sets the *code branches on*: `project_status`, `post_status`, `comment_status`, `message_status`, `media_kind`, `category_kind`.
- Lookup *tables* for anything an admin edits: `roles`, `categories`, `blog_tags`, skill groups.

The rule: changing an enum is a migration and a deploy. Changing a lookup row is a `POST`.

**Slugs are `citext` with partial unique indexes** — `WHERE deleted_at IS NULL`, declared in SQL. Never via a GORM `uniqueIndex` tag, which would let one soft-deleted row block that slug forever.

**Full-text search** uses generated `tsvector` columns with GIN indexes. The two-argument form `to_tsvector('english', …)` is mandatory: the one-argument version reads `default_text_search_config` and is therefore only `STABLE`, which Postgres rejects in `GENERATED ALWAYS AS`. `pg_trgm` provides fuzzy title/slug fallback.

**`analytics` is range-partitioned by month and cookieless.** The visitor identifier is `sha256(salt + date + ip + user_agent)` with the salt rotating daily, so it cannot correlate a visitor across days — which is the entire point. Old partitions are dropped, not deleted row-by-row.

---

## Caching

Redis, cache-aside, with **epoch-counter invalidation**:

```
shdev:v{epoch}:{resource}:{key}
```

Bumping `{epoch}` with a single `INCR` orphans an entire key family instantly; TTL reclaims the memory in the background. This replaces `SCAN`-based invalidation, which is both slow at scale and racy — a key written between the scan and the delete survives.

| Resource | TTL |
|---|---|
| GitHub stats | 6h (+ a 7-day `:stale` copy for graceful degradation) |
| Published content | 5m |
| Dashboard aggregates | 60s |

---

## Real-time

WebSocket via `contrib/v3/websocket` for the admin dashboard — live visitor count, new-message notifications, job status. One SSE endpoint via the in-tree `middleware/sse` for the analytics live tail.

**Neither is hand-rolled, and that's deliberate.** Fiber's `Ctx` is an interface over a pooled struct that is released when the handler returns. `SendStreamWriter`'s callback runs *after* that point, during response serialization — so touching `c` inside it races the pool allocator. The middleware captures `c.Context()` up front and calls `c.Abandon()`, which is the race-free path.

Streaming also dies to buffering in three independent places, and all three need handling: nginx `proxy_buffering` (on by default), gzip/brotli compression buffers, and Cloudflare's ~100 s no-byte 524. The nginx config disables buffering and compression on streaming routes and sets `X-Accel-Buffering: no`; the middleware heartbeats every 15 s, comfortably inside Cloudflare's window.

---

## Observability

**Traces.** OpenTelemetry via `contrib/v3/otel`, propagated into pgx and go-redis so a slow request shows its actual database and cache spans.

**Logs.** `log/slog` with a JSON handler in production, text in development. Every log line inside a request carries `trace_id`, so Grafana can pivot from a Loki line to the Tempo trace.

**Metrics.** Prometheus. The route label is **`c.Route().Path`** — the registered pattern, e.g. `/api/v1/projects/:slug` — never `c.Path()`. Using the concrete path turns every blog slug into its own time series, and label cardinality will take down the TSDB long before request volume does. High-volume counters use `status_class` (`2xx`, `4xx`, `5xx`) rather than exact status codes. No metric is ever labelled with a user ID, IP, slug, or query string.
