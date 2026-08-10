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

## Phase 2 — Public site ✅

- ✅ Site shell: glass header, footer, `Section` primitives, skip link, dark-default theme
- ✅ `projects` vertical slice end-to-end — domain → repo → usecase → handler → DTO → RSC
- ✅ `/`, `/projects`, `/projects/[slug]`, `/about`, `/resume`, `/contact`, `/opensource`
- ✅ Landing sections: hero + typing, terminal preview, featured projects, tech stack, timeline, education, statistics, GitHub heatmap
- ✅ Content seeded from the résumé — verbatim bullets, 8 projects, 4 roles
- ✅ OG image, JSON-LD (Person / ProfilePage / CreativeWork / Breadcrumb), sitemap, robots
- ✅ Contact form: Server Action → API → Postgres, honeypot, spam scoring, rate limiting
- ✅ **Cache Components enabled** — PPR by default; `use cache` + `cacheTag` + `cacheLife`

**Verified, not asserted:**

| Check | Result |
|---|---|
| `golangci-lint run ./...` | 0 issues |
| `go test ./...`, `go vet`, gofmt | clean |
| ESLint, `tsc --noEmit`, Prettier | clean |
| Vitest | 38/38 (21 contrast + 17 Markdown security) |
| `next build` | 21 pages; static shell for 5 routes, PPR for 2 |
| Every route | 7 pages → 200, unknown → 404, sitemap + robots valid |
| Seed idempotence | run twice; row counts identical |
| Years of experience | union **3.17** vs naive sum 3.83 — overlap counted once |
| `updated_at` on a view bump | unchanged; on a content edit, advances |
| Contact form, real browser submit | row in Postgres, IP hashed to 64 hex chars, form reset, confirmation shown |
| Filter island | 8 → EdTech 2 → +Vue.js 2 → clear 8; URL and `aria-pressed` in sync |
| Theme toggle | dark ⇄ light, persisted to localStorage |
| Horizontal overflow @375px | 0px |
| Target sizes @375px | 0 under 24px (11 found and fixed) |
| Heading outline | one h1, no level skips, every landmark named |
| JSON-LD | every block parses; Person carries 3 sameAs, 29 knowsAbout |
| Metric route cardinality | 4 distinct slugs → 1 series |

**Not verified:** axe-core and Lighthouse have not been run — both land in Phase 7 with
Playwright. The checks above cover structure, contrast, target size and overflow, but they
are not a substitute for an automated audit.

**Bugs found and fixed during this phase** (each would have shipped silently):

| Bug | Why it mattered |
|---|---|
| `c.IP()` returned `""` on every request | Fiber's `ProxyHeader` has no fallback to the socket address, so per-IP rate limiting was dead anywhere Cloudflare isn't in front |
| Contact rate limiter never ran | Registered in Fiber v3's variadic slot, which runs *after* the handler — the endpoint looked protected and wasn't |
| `updated_at` advanced on page views | Sitemap `lastmod` would have told crawlers the content changed on every visit |
| …and the first fix for it silently did nothing | STORED generated columns are NULL in `NEW` inside a BEFORE trigger, so the guard never matched |
| `app/page.tsx` shadowed `app/(site)/page.tsx` | Both map to `/`; Next picked the Phase 1 design-system page as the homepage |
| Vitest `include` skipped `.tsx` | The runner reported green by never collecting component tests |
| 11 footer links under 24px | WCAG 2.5.8 failure; the spacing exception did not apply either |
| `.ONESHELL:` in the Makefile | macOS ships GNU Make 3.81, which predates it — every multi-line recipe was broken |
| Inline `# comment` in `.env` | Make keeps the whitespace before a stripped comment, shadowing Compose's clean value |

Loki end-to-end ingestion is still unverified (carried over from Phase 1).

---

## Phase 3 — Blog ✅

- ✅ `blog` + `comments` vertical slice — repo → usecase → handler → DTO → RSC
- ✅ **The MDX/database security split, enforced in three independent places**
- ✅ MDX pipeline (`@mdx-js/mdx`), Shiki singleton with a 15-language allowlist, dual-theme output
- ✅ Sanitised Markdown pipeline for database content — no JSX, no HTML string, no `dangerouslySetInnerHTML`
- ✅ `/blog`, `/blog/[slug]`, filters, TOC with scroll-spy, reading progress, related posts
- ✅ Comments: Server Action → API → Postgres, honeypot, spam scoring, one-level threads, moderation
- ✅ RSS 2.0, sitemap entries, per-post OG images, `BlogPosting` JSON-LD
- ✅ `blogsync` indexes git-tracked `.mdx` into the DB and archives orphans
- ✅ Scheduled posts promoted by an in-process ticker

### The security split

MDX compiles to JavaScript, so rendering MDX that arrived over the network is remote
code execution. Three independent layers, each catching a different mistake:

| Layer | Mechanism |
|---|---|
| Database | `CHECK (format <> 'mdx' OR source = 'file')` — the combination cannot be stored |
| API | `PostDetail` omits `body` entirely for file-sourced posts, so no response carries compilable MDX |
| Web | `renderMdxArticle(slug)` takes a **slug**, not a string — there is no parameter to pass an API response to |

The third is the load-bearing one: the constraint only protects the combination it
names, and `source='file', format='mdx', body='<script>'` satisfies it perfectly. A
missing parameter is a type error; a rule in a comment is not. `tests/content-pipeline.test.tsx`
asserts the module exports nothing that accepts MDX as a string.

**Verified, not asserted:**

| Check | Result |
|---|---|
| `golangci-lint run ./...` | 0 issues |
| `go test ./...`, `go vet`, gofmt | clean |
| ESLint, `tsc --noEmit`, Prettier | clean |
| Vitest | **72/72** (21 contrast + 17 legacy Markdown + 21 content pipeline + 13 feed) |
| `next build` | 29 pages; 5 articles prerendered, `/blog` + `/blog/[slug]` PPR |
| DTO body split | file post → `body` absent, `file_path` present; DB post → the reverse |
| Path traversal into the content dir | 9 hostile slugs, all rejected |
| Raw HTML / `javascript:` / `data:` in DB Markdown | rendered as inert text; no `<script>`, `<img>`, `<iframe>` emitted |
| MDX `<Callout>` | compiles and renders — proof the trusted path really does evaluate JSX |
| Shiki dual theme | dark `rgb(230,237,243)` ⇄ light `rgb(31,35,40)`, background from the design system in both |
| RSS | parses as XML; survives `<`, `&`, quotes and a control character; RFC 822 dates |
| Seed + MDX sync idempotence | run twice; 5 posts, 16 tags, counts identical |
| Tag intersection | 5 → PostgreSQL 2 → +Triggers 1 → cleared 5, URL and `aria-pressed` in sync |
| `categories.item_count` trigger | moves on category change AND on publish/unpublish |
| Comment submit, real browser | row in Postgres, IP hashed to 64 hex chars, pending, confirmation focused |
| Honeypot | 201 with no id, nothing stored |
| Spam scoring | link-stuffed comment quarantined, still stored |
| Reply depth | reply to a reply rejected with a field error |
| Comment payload | no email, IP hash or user agent on the wire |
| Unknown slug | `/blog/*`, `/projects/*` and the OG image all 404 |
| Horizontal overflow @375px | 0px |
| Heading outline, target sizes | one h1, no skips, 0 targets under 24px |

**Bugs found and fixed during this phase:**

| Bug | Why it mattered |
|---|---|
| **Unknown slugs returned 500, not 404** (pre-existing, Phase 2) | An error thrown inside a `use cache` scope is serialised, so `instanceof ApiError` at the call site is false and the catch fell through. A 404 de-indexes a URL; a 500 makes a crawler retry it forever. Fixed by returning `null` from the cached reader |
| Shiki painted a background on every token | Custom properties inherit, so each span resolved `--shiki-dark-bg` to GitHub's colour over the design system's — a visible box per token. Measured pre-fix: pre `#050a0d`, spans `#0d1117` |
| `categories.item_count` was never maintained | Declared in Phase 1, exposed as `count` on every category — the projects filter bar had shown "FinTech 0" since it shipped |
| Category and tag rendered the same word twice | "Security" is legitimately both; one filled, one outlined, reads as a bug |
| Back links under 24px | WCAG 2.5.8, the same failure as Phase 2's footer, in a new place |
| `generateStaticParams` on the OG image route | Generated 5 pages per build that were then discarded — the route is dynamic regardless. Removed, with the measurements recorded in the file |
| Seed looked up every category as `kind='project'` | Blog categories silently failed to resolve on a fresh database |

**Not verified / open:**

- **React error #418 (hydration mismatch) fires on every page**, including `/projects`,
  so it predates this phase. It is RECOVERABLE — React re-renders the affected subtree
  and everything works: the theme toggle, both filter bars, the comment form and the TOC
  were all driven successfully in a real browser. The exact mismatching node is
  unidentified because the dev server, which prints the diff, hangs on this machine.
  It costs a client re-render, not correctness. Worth fixing in Phase 7.
- It also cost time here: the duplicate filter bar it produces in the DOM
  (React's streaming buffer under `<div hidden id="S:0">`) made the filters *look*
  broken, and the first diagnosis — "the filter island does not hydrate" — was wrong.
- axe-core and Lighthouse still unrun (Phase 7).
- Loki end-to-end ingestion still unverified (carried from Phase 1).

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
