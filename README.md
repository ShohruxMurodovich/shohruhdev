# shohruhdev.uz

Personal developer platform for **Shohrux Abdullaev** — full-stack engineer, Tashkent.

A public portfolio, technical blog, developer-tool playground and interactive terminal, backed by a Go API with a full admin CMS. Built to production standards rather than portfolio standards: real observability, real auth, real migrations, real tests.

[![CI](https://github.com/ShohruxMurodovich/shohruhdev/actions/workflows/ci.yml/badge.svg)](https://github.com/ShohruxMurodovich/shohruhdev/actions/workflows/ci.yml)

---

## Stack

| Layer | Choices |
|---|---|
| **Web** | Next.js 16 (App Router, RSC), React 19, TypeScript, Tailwind CSS v4, shadcn/ui, Motion |
| **API** | Go 1.24, Fiber v3, PostgreSQL 17, Redis 7, GORM, goose migrations |
| **Storage** | MinIO (S3-compatible), presigned uploads |
| **Auth** | JWT access + rotating refresh tokens with reuse detection, OAuth (GitHub + Google), RBAC |
| **Observability** | OpenTelemetry, Prometheus, Grafana, Loki + Promtail, `log/slog` |
| **Infra** | Docker Compose, Nginx, Cloudflare, GitHub Actions |

Architecture: **Clean Architecture** with an enforced dependency boundary — `domain` imports nothing but `uuid`, and `depguard` fails CI if any layer reaches inward incorrectly.

---

## Quick start

Requires Docker, Go 1.24+, Node 22+, pnpm 9+.

```bash
make setup    # copy .env, install deps
make dev      # bring the whole stack up, wait for health
```

| | |
|---|---|
| Web | http://localhost:3000 |
| API health | http://localhost:8080/api/v1/health |
| API docs | http://localhost:8080/docs |
| Grafana | http://localhost:3001 |
| Prometheus | http://localhost:9090 |
| MinIO console | http://localhost:9001 |

`make help` lists every target.

For day-to-day work, `make dev-local` runs only the infrastructure in Docker and leaves the API and web app to run natively with hot reload:

```bash
make dev-local
make api       # terminal 1
make web       # terminal 2
```

---

## Layout

```
apps/
├─ web/          Next.js 16 App Router — feature-sliced, app/ is routing only
└─ api/          Go service — Clean Architecture, own go.mod
packages/
├─ api-client/   Typed TS client, generated from the OpenAPI spec
└─ tsconfig/     Shared TS config
deploy/
├─ compose/      docker-compose.yml + prod overlay
├─ nginx/        Reverse proxy, SSE/WebSocket handling, Cloudflare real-IP
└─ observability/ Prometheus, Loki, Promtail, OTel Collector, Grafana
docs/            Architecture, API, deployment, roadmap
```

---

## Common tasks

```bash
make test              # every suite
make lint              # golangci-lint + eslint + tsc --noEmit
make migrate           # apply pending migrations
make migrate-create NAME=add_foo
make openapi           # regenerate spec, then the typed TS client
make backup            # gzipped pg_dump (runs inside the container)
make logs SERVICE=api
```

---

## Things worth knowing before you change something

A few decisions here look arbitrary but are load-bearing. Each is documented at its site; this is the index.

- **The brand color `#006295` is a fill, never foreground ink.** At `oklch(0.475 0.112 241.67)` it sits on the sRGB gamut wall and measures 2.98:1 on the dark background — failing even the 3:1 non-text floor. The design system splits it into three roles (`--brand` fill / `--brand-fg` text / `--ring` edge). `apps/web/tests/contrast.test.ts` asserts every ratio, so drifting from this fails CI. See [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md#design-system).
- **Unique indexes are declared in migrations, never with GORM tags.** A `uniqueIndex` tag combined with soft delete permanently blocks reusing a slug, because the soft-deleted row still occupies the index. All slug uniqueness is a *partial* index `WHERE deleted_at IS NULL`.
- **Never hand-roll streaming in a Fiber handler.** `Ctx` is pooled and reclaimed when the handler returns, so a goroutine that outlives it is a use-after-free. Use the in-tree `middleware/sse` and `contrib/v3/websocket`, which capture the context correctly.
- **Prometheus route labels use `c.Route().Path`, not `c.Path()`.** The latter turns every blog slug into its own time series.
- **`pg_dump` runs inside the container.** The local `psql` client is 14 and the server is 17; the client refuses to operate across that gap.
- **Don't build images on an Apple Silicon Mac and push them.** A VPS on amd64 will reject them with `exec format error`. CI builds multi-arch.

---

## Docs

- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — layer contract, design system, data model
- [`docs/API.md`](docs/API.md) — REST surface, auth flow, error envelope
- [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) — VPS provisioning, TLS, Cloudflare, backups
- [`docs/ROADMAP.md`](docs/ROADMAP.md) — phased build plan and status

---

## License

Source is MIT. Content — résumé text, biography, project write-ups, blog posts, images — is **not** licensed for reuse.
