# Roadmap

Each phase ends with something that runs. No stubs, no placeholder implementations.

Status legend: ✅ done · 🚧 in progress · ⬜ not started

---

## Phase 1 — Foundation ✅

Monorepo, design system, database schema, and the full local stack.

- ✅ Monorepo root: `go.work`, pnpm workspace, Makefile, `.env.example`, `.gitignore`
- ✅ `apps/web` scaffold, versions pinned and verified against the registry
- ✅ Design system: `theme.css` three-role accent, `base.css`, `utilities.css`, fonts
- ✅ **Contrast test** — 21 assertions, parses the real CSS; caught 3 genuine failures
- ✅ Flat ESLint with motion-bundle import zone, Prettier, `lib/utils`, `lib/env`
- ✅ Go API: config, container, 24 domain files, health, graceful shutdown, slog
- ✅ All 6 goose migrations (30 tables) — applied, rolled back to 0, re-applied
- ✅ `docker-compose.yml` — 13 services, healthchecks, ordered startup
- ✅ Nginx + Prometheus + Loki + Promtail + OTel Collector + Grafana provisioning
- ✅ `.golangci.yml` with depguard enforcing the layer boundary

**Verified, not asserted:**

| Check | Result |
|---|---|
| `golangci-lint run ./...` (20 linters) | 0 issues |
| depguard actually blocks a GORM import in `domain` | confirmed by temporarily adding one |
| Migrations up → down-to 0 → up | clean round trip, 30 tables → 1 → 30 |
| Slug reuse after soft delete | succeeds; duplicate *live* slug still rejected |
| `format='mdx' + source='database'` | rejected by CHECK constraint |
| Contrast suite | 21/21 |
| `tsc --noEmit`, ESLint, Prettier, `next build` | all clean; statically prerendered |
| Design system in browser, 375px + 1280px, dark + light | correct; fixed 75px overflow found at 375px |
| Full stack `docker compose up` | postgres/redis/minio/api all healthy |
| `/api/v1/health/ready` | postgres 787µs, redis 560µs |
| Distroless self-probe healthcheck | container reports healthy |
| Graceful shutdown on SIGTERM | drains, closes redis→postgres (reverse order), exit 0 |
| Prometheus scraping the API | `health=up`, metrics queryable |
| Metric route cardinality | two unknown paths → one `route="/*"` series |
| Grafana datasource provisioning | Prometheus + Loki auto-registered |
| Nginx config syntax | `nginx -t` passes |

**Not verified:** Loki end-to-end ingestion. Docker Desktop ran out of resources twice
while the full 9-service stack was up, and the check was cut short. The config is
written and Loki/Promtail both start; whether log lines land in the index is
unconfirmed. Worth a look when the observability stack is next up.

---

## Phase 2 — Public site ⬜

- Site shell: glass header, footer, `Section` primitives, skip link, dark-default theme
- `projects` vertical slice end-to-end — the pattern every later resource copies
- `/`, `/about`, `/resume`, `/contact`, `/opensource`
- Landing sections: hero with typing animation, terminal preview, featured projects, tech stack, experience timeline, education, statistics, GitHub heatmap
- Content seeded from the résumé
- OG image generation, JSON-LD, sitemap, robots

**Exit criteria:** every public route renders real content, passes axe, and meets the Core Web Vitals targets.

---

## Phase 3 — Blog ⬜

- MDX pipeline, Shiki singleton with a language allowlist, TOC, reading progress, reading time
- RSS, sitemap entries, per-post OG images
- Comments with moderation
- **Security split:** MDX+JSX only for git-reviewed files; DB-authored posts are Markdown-only through a sanitizing rehype chain

---

## Phase 4 — Playground ⬜

13 tools behind a lazy registry: JSON formatter, JWT decoder, Base64, UUID, regex tester, Markdown preview, cron parser, SQL formatter, color generator, password generator, hash generator, timestamp converter, QR generator.

All client-side, enforced. Regex tester runs in a Worker with a kill-switch watchdog.

---

## Phase 5 — Terminal ⬜

Command registry, shared content snapshot, history, autocomplete, `neofetch`. Keyboard-trap-free completion and a live region for screen readers.

---

## Phase 6 — Admin ⬜

Auth guard, `defineResource` collapsing 13 screens into 13 config files, Tiptap editor, MinIO presigned uploads with progress, draft/publish, RBAC, analytics dashboard over WebSocket.

---

## Phase 7 — Hardening & docs ⬜

axe sweep, keyboard journeys, bundle budgets in CI, Lighthouse, visual baselines, full test pyramid, multi-arch image builds, complete documentation.

---

## Deliberately out of scope

- **AI chatbot.** Cut by decision. The site instead *showcases* the LLM copilot Shohrux shipped at Citi Fuel as portfolio evidence, which is more credible than bolting one on.
- **i18n.** No existing precedent in any of his projects; adding it now would be speculative. The schema doesn't preclude it.
- **Fabricated testimonials or certificates.** Both systems are built and seed empty; sections stay hidden until real entries exist.

---

## Deferred, with a trigger

| Item | Revisit when |
|---|---|
| Bump to TypeScript 7 | `typescript-eslint@9` ships with a `<8.0.0` peer range |
| Newsletter / email capture | There's an audience to send to |
| Postgres read replica | Read load actually warrants it |
| Cloudflare Workers edge caching | Origin CPU becomes the bottleneck |
