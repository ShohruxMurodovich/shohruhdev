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
  *(Correction, Phase 7: the dev server does not hang and compiles fine. Requests
  stall because the `(site)` layout fetches `/api/v1/profile` and the API was not
  running. See Phase 7.)*
- It also cost time here: the duplicate filter bar it produces in the DOM
  (React's streaming buffer under `<div hidden id="S:0">`) made the filters *look*
  broken, and the first diagnosis — "the filter island does not hydrate" — was wrong.
- axe-core and Lighthouse still unrun (Phase 7).
- Loki end-to-end ingestion still unverified (carried from Phase 1).

---

## Phase 4 — Playground ✅

- ✅ Registry/loader split — metadata and implementations in different modules
- ✅ 13 tools, each `logic.ts` (pure, tested) + `ui.tsx` (a shell over it)
- ✅ Every tool in its own chunk, loaded `ssr: false`
- ✅ Regex tester in a Worker with a 250 ms `terminate()` watchdog
- ✅ **The privacy claim enforced by a test**, not just written on the page
- ✅ 13 real pages with their own titles, descriptions and sitemap entries

### Client-only, enforced

`/playground` tells visitors nothing they type is transmitted. Every tool site says
that; some are lying. So `tests/playground-client-only.test.ts` reads the sources
and fails the build if any tool gains `fetch`, `XMLHttpRequest`, `WebSocket`,
`EventSource`, `sendBeacon`, `RTCPeerConnection`, `next/headers`, `next/cache`,
`server-only` or `"use server"` — and asserts `ssr: false` for all thirteen.

A source scan cannot prove the absence of exfiltration in general. It can make the
realistic mistake impossible: somebody adding a `fetch` for a lookup and not
thinking about the promise on the index page.

The JWT decoder gets its own assertions — no identifier resembling a key, exactly
one editable field, no crypto library imported. A JWT debugger with a secret box
trains people to paste production signing keys into a web page.

**Verified, not asserted:**

| Check | Result |
|---|---|
| ESLint, `tsc --noEmit`, Prettier | clean |
| Vitest | **229/229** (76 playground logic + 42 client-only + 39 colour + 72 earlier) |
| `next build` | 44 pages; all 13 tools prerendered |
| Chunk isolation | each tool in its own chunk, 10–21 KB; **no chunk holds two tools** |
| The QR encoder | present in exactly one chunk — `/playground/uuid` does not ship it |
| Worker kill-switch | `(a+)+$` vs 30 non-matching chars → "Terminated after 250 ms", main thread still responsive (the measuring script kept running) |
| Normal regex run | named groups, positions, `0 ms in the Worker`, budget shown |
| Colour maths | every conversion checked against culori across 12 sample colours |
| QR output | version 2, 25×25 modules, one `<path>` with 168 merged runs, `crispEdges`, `role="img"` |
| Every route | 13 tools + index → 200, unknown tool → 404, 13 sitemap entries |
| Horizontal overflow @375px | 0px |
| Target sizes | checkbox inputs are 16px but sit inside 24×95px clickable labels — WCAG 2.5.8 measures the target |

**Bugs found and fixed during this phase:**

| Bug | Why it mattered |
|---|---|
| **The regex Worker was never sent the request** | `postMessage` was missing — the tool would have shown "Running…" forever. Caught by ESLint's unused-parameter rule, not by anything I wrote |
| **`#006295` on the background is 3.08:1, not 2.98:1** | Wrong in ARCHITECTURE.md and in a published blog post; `theme.css` had 3.00. 2.98 fails the 3:1 non-text floor and 3.08 scrapes past it, so the claim "fails even the non-text minimum" was true of the card and had been generalised to both. Found by pinning the measurements as a regression test |
| The QR preview rendered inverted | `currentColor` on a dark theme gives light-on-dark, which is out of spec. Most scanners cope; "most" is doing a lot of work for something whose purpose is being pointed at by an arbitrary phone |
| JSON parse errors pointed at line 1 | V8 ≥11.4 replaced the character offset with a quoted excerpt for several error kinds, so the position regex found nothing and the caret landed confidently in the wrong place |
| `*/n` inside a docblock | The step syntax closes a block comment; the parser read the rest of the file as code |
| `hashBytes` typed as a bare `Uint8Array` | TypeScript 5.7+ makes the backing buffer a type parameter, and `crypto.subtle.digest` rejects a SharedArrayBuffer view — hashing memory another thread can mutate has no defined result |
| The sample JWT was expired | `exp` was 2025-08-11, so the example opened showing a red "Expired" banner |
| setState-in-effect in three tools | The Phase 2 rule again. Replaced with lazy initialisers plus React's render-time adjustment pattern, which avoids the wasted commit and the empty first frame |

**Notes:**

- `sql-formatter` (the package) is 3 MB unpacked because it carries a grammar per
  dialect. The formatter here is hand-written: ~250 lines, and the tokeniser keeps
  string literals, dollar-quoted bodies and nested block comments intact.
- The colour conversions are hand-written for the same reason — culori stays a
  devDependency and the tests check every function against it, which is stronger
  evidence than shipping it would have been.
- `uqr` (77 KB, zero-dependency) does the QR encoding. A hand-rolled encoder that
  is subtly wrong produces a square that looks right and fails at the till.

---

## Phase 5 — Terminal ✅

- ✅ 21 commands in a registry, every one a pure function from (args, content) → lines
- ✅ One content snapshot, assembled server-side from the same cached readers the site uses
- ✅ Structured output segments — never HTML strings, so links are real links
- ✅ History (↑/↓), Tab completion, Ctrl+L, Ctrl+C, Escape
- ✅ **Tab completion that is not a keyboard trap**
- ✅ `role="log"` scrollback, reachable by keyboard
- ✅ A fake filesystem that maps onto real routes — `cd projects` genuinely navigates

### The keyboard trap, avoided

Almost every web terminal binds Tab to completion unconditionally, which means
focus enters the input and cannot leave by keyboard — a WCAG 2.1.2 failure that
strands a keyboard user with no recourse but the browser's own UI.

The rule here: Tab completes **only** when the input is non-empty, the caret is at
the end, and there is at least one candidate. Otherwise Tab does what Tab does.
Shift+Tab is never intercepted. Driven in a real browser:

| Situation | Tab intercepted? |
|---|---|
| Empty input | **no** — focus moves |
| No candidates (`zzzz`) | **no** — focus moves |
| Caret mid-string | **no** — focus moves |
| Shift+Tab, any state | **no** — focus moves |
| Candidates, caret at end | yes — completes `neo` → `neofetch` |

Ambiguous completion returns the longest common prefix and lists the candidates
rather than silently choosing one — `p` stays `p` and shows `posts projects pwd`.

**Verified, not asserted:**

| Check | Result |
|---|---|
| ESLint, `tsc --noEmit`, Prettier | clean |
| Vitest | **281/281** (52 new terminal + 229 earlier) |
| `next build` | 45 pages; `/terminal` fully static |
| Keyboard-trap rules | all five cases, driven in a browser (table above) |
| History | ↑ walks back, ↑↑ further, ↓ forward — correct entries |
| `neofetch` | ASCII art + 11 facts, every figure from the snapshot |
| Line wrapping in `neofetch` | **0 of 18 lines wrap** — the art stays aligned |
| `cd projects` | returns a navigate effect and actually routes |
| `projects` | 6 real links to real slugs |
| Unknown command | "command not found" + nearest match; no suggestion when nothing is close |
| Ctrl+L | clears the scrollback |
| Empty snapshot | every command runs without throwing |
| `role="log"`, `tabIndex=0`, labelled input | present |
| Horizontal overflow | 0px |

**Bugs found and fixed during this phase:**

| Bug | Why it mattered |
|---|---|
| `neofetch` output wrapped and broke the art | "Full Stack Developer (React / Python / LLM) @ Citi Fuel (Staff Atlantic LLC)" is 76 characters; it wrapped and pushed every subsequent art row across. Split into `role` and `company`, each truncated to a column — the aligned block is the entire visual idea |
| The landing preview still advertised the terminal as "arriving in a later phase" | It had arrived |

**Note:** the terminal needs JavaScript to be interactive, and a `<noscript>` says
so rather than presenting an input that silently swallows what is typed into it.
The banner and chrome still server-render, so the page has content for a crawler.

---

## Phase 6 — Admin ✅

- ✅ **6a** — authentication: bcrypt cost 12, refresh rotation with family-wide reuse detection, Redis JTI denylist, admin bootstrap
- ✅ **6b** — admin API: 75 endpoints, media content verification, RBAC on every route
- ✅ **6c** — admin shell: `proxy.ts` guard, in-memory access token, RBAC-aware navigation
- ✅ **6d** — `defineResource`: **18** resources reduced to one table and one form
- ✅ MinIO presigned uploads with real progress via `XMLHttpRequest`
- ✅ Draft/publish, reorder UI, analytics dashboard

### Two decisions that departed from the plan

**Tiptap was dropped.** Database posts are stored as Markdown and rendered through a
sanitising rehype chain, so a rich-text editor would mean round-tripping Markdown
through ProseMirror on every load and save — lossy for GFM tables, footnotes and raw
autolinks — and its canvas would still only *approximate* the published page. Instead
the preview calls the site's own renderer through a Server Action, so what the editor
shows is what ships because it is the same function.

That action returns a **hast tree, not React elements**. Returning elements fails with
`Could not find the module ".../code-block.tsx#CodeBlock" in the React Client Manifest`:
a Server Action can return elements, but every Client Component in the returned tree
must be in *that action's* client manifest, and these are registered for the routes
that render them. The split follows the trust boundary instead — the server parses,
sanitises and highlights; the client maps tag names to components it already has.

**Verified, not asserted:**

| Check | Result |
|---|---|
| Refresh-token replay | both rows of the family revoked, confirmed in Postgres |
| Signed-out access token | refused while still cryptographically valid |
| `alg=none` | rejected in four spellings |
| Timing equaliser | **mutation-tested** — deleting `auth.VerifyDummy` dropped the unknown-email path from 265 ms to 42 ns, and the test caught it |
| HTML document declared `image/png` | refused, row purged from Postgres *and* object deleted from MinIO |
| Editor role | 403 on users, settings, dashboard and purge |
| `<script>` in the admin Markdown preview | rendered as literal text; zero script elements |

**Bugs found and fixed during this phase:**

| Bug | Why it mattered |
|---|---|
| **`char(n)` is blank-padded** | `''` stores as N spaces, and bpchar comparison ignores trailing spaces *inside SQL* while the Go driver returns the padded string. `checksum != ""` was therefore true for fresh rows, so `CompleteUpload` took its already-verified early return and never sniffed the content — the entire upload security boundary was bypassed. Found because a test upload reported `width 0, height 0`. Fixed by migrating six columns to `text` |
| `ErrLastAdmin` returned 500 | An unmapped sentinel told the admin "an unexpected error occurred" when deleting the last administrator. Fixed with a `domain.PublicMessage` opt-in so useful text survives the canned per-category message |
| Testimonials could never be published | `is_published` gated display and defaulted false correctly, but `TestimonialInput` never carried it |
| `AdminSystem` was never wired | A nil handler pointer is neither a compile nor a registration error: Go takes a method value on a nil pointer happily, so the route registered, the server started, every probe passed, and the first request panicked. Fixed, and `Deps.Validate()` added so the whole class fails at boot |
| A wrong password triggered refresh-and-retry | `adminFetch` retried every 401, including the sign-in call itself |
| The closed mobile drawer was keyboard-reachable | At 375 px focus landed on "Projects" at x=-256. `aria-hidden` would not have fixed it — it hides from screen readers while leaving the element focusable. `visibility: hidden` removes it from the a11y tree *and* the tab order |
| The root skip link pointed at nothing | `href="#main"` lives in the root layout, but only `(site)` provided the target — and the admin rendered a second skip link besides. One link now; every route group provides `id="main"` |
| Reorder lost focus at position 1 | Moving to the top disables the up button, and a disabled button cannot hold focus, so focus fell to `<body>`. Direction-aware fallback, as pagination does at the first page |

---

## Phase 7 — Hardening & docs 🚧

- ✅ CI: lint/test/build jobs, `openapi-drift` gate, Dependabot for actions and dependencies
- ✅ Bundle budget enforced in CI — `apps/web/scripts/bundle-budget.mjs`, gzip, with the shared First Load JS baseline as the primary gate
- ✅ Documentation: `README`, `ARCHITECTURE`, `API`, `DEPLOYMENT`, `ROADMAP`
- ⬜ axe-core sweep on every public route
- ⬜ Full keyboard journeys through terminal, playground and admin forms
- ⬜ Lighthouse — p75 mobile 4G: LCP < 2.0 s, INP < 150 ms, CLS < 0.05
- ⬜ Playwright visual baselines and e2e journeys
- ⬜ Multi-arch image builds (`linux/amd64,linux/arm64`)
- ⬜ React #418 — still undiagnosed

### The "dev server hangs on this machine" note was wrong — twice over

Recorded in Phases 3 and 5 as a property of the dev server. It is not, and the first
replacement theory was wrong too, so both are written down here rather than quietly
replaced.

**It is not a hang, and not a compile failure.** `next dev` compiles the route
perfectly well. The request never returns because the `(site)` layout fetches
`/api/v1/profile`, the API is not running, and the fetch retries until it aborts on
timeout — so every public route stalls, because every public route renders that layout.
`docker info` on the same machine reports no daemon. Bring the API up and the dev
server behaves.

**The CSS error really is noise, as `postcss.config.mjs` already said.** Turbopack's
flood of `Can't resolve '../styles/theme.css'` resolves the import correctly through
its own path afterwards. `globals.css` has never needed changing, and the temptation
to "fix" it on the strength of a screenful of red is exactly the trap that comment
was written to stop.

**A separate, real fault on this machine:** launching Docker Desktop reliably exhausts
the process table. `posix_spawn` starts returning `EAGAIN`, which kills the shell
outright — every command, down to `true`, exits 1 with no output — and takes any
running dev server with it. Reproduced twice. It is an environment problem, not a
repository one, but it is what stops the API coming up, which is what leaves #418
undiagnosed.

So #418 waits on one thing only: a running API, so a dev-mode page can render and
print the unminified message naming the mismatched node.

Two candidates *are* eliminated. The theme toggle is not it — it renders both icons and
both labels and lets CSS choose, so there is no state for server and client to disagree
about. Nor is the apparent duplicate project card: `closest('div[hidden]')` places it in
`div#S:2`, React's streaming buffer, **the same artefact that produced the wrong
diagnosis in Phase 3**. Excluding it, server and client text-node counts both come to
200 — so the visible text matches and the mismatch is structural or an attribute.

---

## Design system rewrite (2026) 🚧

Redesign-Overhaul with the brand preserved, run against the `design-taste-frontend`
skill. Dials: `DESIGN_VARIANCE 8`, `MOTION_INTENSITY 6`, `VISUAL_DENSITY 4` — the
developer-portfolio preset plus the overhaul bump, with motion held one step below
the bump because the audience is technical and the plan commits to INP < 150 ms.

**The three-role brand triad is untouched.** `#006295` remains the fill, `#50a4de`
the accent text, `#2585c0` the ring. Everything else was rebuilt.

| | Before | After |
|---|---|---|
| Page / card | `#030609` / `#0f1318` | `#06080b` / `#14171b` — wider step, so a card reads as elevated without a border proving it |
| Neutral chroma | 0.012 @ hue 248 | 0.007–0.011 @ hue 250 — greys recede so the only colour on the page is the accent |
| Display face | Inter | **Geist** (`next/font`, self-hosted) |
| Radii | 7 numeric steps | Semantic lock: `control` 10px / `surface` 14px / `well` 12px / `pill` full |
| Shadows | `oklch(0 0 0 / …)` | Hue-250 tinted, plus a `--shadow-edge` inset highlight |
| Section rhythm | ad hoc per component | `--section-gap{,-sm,-lg}` tokens |

JetBrains Mono was deliberately **kept**: `neofetch` prints ASCII art beside a fixed
column and a 76-character line already broke that alignment once in Phase 5. A mono
swap re-opens that risk for a change nobody would consciously notice.

**Two comments that were lying, now true:**

- `theme.css` claimed its shadows were "tinted with the neutral hue instead of pure
  black" while every value was literally `oklch(0 0 0 / …)`. The compiled CSS now
  emits `#01020375`, not `#000000`.
- The glass tokens claimed a `prefers-reduced-transparency` fallback that did not
  exist anywhere. It does now — the background token collapses to a solid surface in
  `base.css`, and the `backdrop-filter` is dropped in `utilities.css`. It has to be
  split across both files: zeroing `--glass-blur` would leave `blur(0px)` still
  forcing a compositor layer, and `utilities.css` is imported after `base.css`, so an
  equal-specificity rule there would lose on source order.

**Verified, not asserted:**

| Check | Result |
|---|---|
| Palette designed against thresholds *before* writing CSS | 46 pairs computed with culori, all pass |
| `tests/contrast.test.ts` | **21/21** against the rewritten theme |
| Full Vitest suite | **286/286** |
| `tsc --noEmit`, ESLint | clean |
| Turbopack compile | `✓ Compiled successfully in 5.1s` |
| Compiled token values | `--background:#06080b`, `--card:#14171b`, `--foreground:#f4f5f7` |
| Lightning CSS rounds oklch→sRGB differently from culori | `--border-control` ships as `#696e74`, not the computed `#6a7078`; re-measured at **3.90 / 3.50 / 3.70:1** — still clears the 3:1 floor on all three surfaces |

### Pass 2 — composition

**Eyebrows: 9 removed.** The skill's mechanical rule is at most `ceil(sections / 3)`
small-caps labels above section headings. The landing page had 6 on 9 sections
against a budget of 3, and `/about` and `/opensource` each had 3 on 4 sections
against a budget of 2 — all three consecutive, which also breaks the adjacency rule.

They came from `SectionHeading`'s `eyebrow` prop: the primitive offered one, so every
section got one, which is exactly the templated rhythm the rule exists to prevent.
Every removed label was already restated by its own heading — "Selected work" above
*Systems that shipped*, "Toolkit" above *What I build with*, "Trajectory" above *How
I got here*. One survives per page, plus the hero's availability pill, which is real
status rather than decoration.

The one eyebrow carrying information its heading did not — `Pinned` / `Recent` on
`/opensource` — was folded into the title (*Pinned repositories* / *Recent
repositories*) rather than deleted. An eyebrow budget is a reason to stop decorating,
not a reason to drop a fact.

| Page | Sections | Eyebrows | Budget |
|---|---|---|---|
| home (incl. hero pill) | 9 | 1 | 3 |
| about | 4 | 1 | 2 |
| opensource | 4 | 1 | 2 |
| projects · blog · playground · contact · terminal | 1 each | 1 each | 1 |

**Hero.** It carried five text elements against a maximum of four, the fifth being a
location line *below the CTAs* — the post-CTA micro-strip the skill bans outright.
Removed; the location still renders in the site footer on every page and again on
`/contact` and `/resume`. The headline also stepped down one rung (`lg:text-6xl` →
`sm:text-5xl`) with the measure widened to `max-w-4xl`: the rebuilt scale is larger at
the display end, so the old class would have grown a seven-word headline to ~104px and
three lines, and the rule is two.

**Em-dashes: 15 removed from visible copy** — page titles, metadata descriptions, OG
alt text, the RSS feed title, résumé date ranges and body copy. Replaced with `·`,
a colon, a semicolon or "to" depending on the job. Source comments were deliberately
left alone: the rule is about what a reader sees on the page.

**Section rhythm centralised.** `Section` previously used `py-16 sm:py-24` — one jump
at 640px, so a 700px tablet and a 2560px display got identical vertical space. It now
consumes the `--section-gap` clamps, verified in the shipped CSS as
`clamp(5rem, 3.4rem + 8vw, 9rem)`.

**Clean on the mechanical checks:** no `h-screen` (viewport stability), no marquees,
no version labels, no section-numbering eyebrows, no decorative scroll cues.

**Still to do**, because it needs a rendered page and the API is down: section-layout
repetition and the zigzag cap (both require seeing the composition), bento cell
counts, and Section 4.8's real-image rule — project cards still use generated gradient
placeholders, which is outstanding item 2 in the plan and needs assets rather than
code.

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
