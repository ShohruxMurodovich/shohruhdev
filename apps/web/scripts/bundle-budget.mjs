#!/usr/bin/env node
/**
 * First Load JS budget, enforced in CI.
 *
 * ── WHY A SCRIPT AND NOT THE `next build` TABLE ──
 *
 * `next build` prints a Route/Size/First Load JS table, and it is tempting to grep
 * it. That table is human output: it is ANSI-coloured, it rounds to one decimal,
 * it changes shape between minor releases, and it prints "First Load JS shared by
 * all" as a single line that has moved twice. A gate built on parsing it fails for
 * reasons that have nothing to do with the bundle.
 *
 * The build manifest is the machine-readable version of the same information, and
 * it is what Next itself renders that table from.
 *
 * ── WHAT IS MEASURED ──
 *
 * The SHARED BASELINE: the chunks every route loads before any route-specific code
 * — `rootMainFiles` plus `polyfillFiles` from `.next/build-manifest.json`. This is
 * the number worth guarding, because it is the one that regresses invisibly. A
 * heavy import added to a component that happens to be in the shared graph does
 * not show up as "the page I was working on got bigger"; it shows up as every page
 * getting bigger, which nobody notices in review.
 *
 * That is not hypothetical here. Importing `motion` directly instead of `m` from
 * `motion/react-m` pulls the animation runtime into a shared chunk — roughly 34 KB
 * gzip — and the site keeps working perfectly, just slower for everyone, forever.
 * This gate is what turns that into a failed build.
 *
 * Also measured, more loosely: total client JS, and the largest single chunk.
 * Total catches "we added a dependency to one route" drift. Largest-chunk catches
 * a failed code-split, where a lazily-loaded tool ends up merged into a common
 * chunk and stops being lazy.
 *
 * ── GZIP, NOT RAW ──
 *
 * Raw byte counts are meaningless for a site behind Nginx and Cloudflare, both of
 * which compress. Level 9 is used because that is what every published bundle-size
 * figure uses, so these numbers are comparable to the ones in the ecosystem.
 * Brotli would be closer to what Cloudflare actually serves, but gzip is the
 * conservative direction: brotli is smaller, so passing the gzip budget implies
 * passing the equivalent brotli one.
 */

import { gzipSync } from "node:zlib";
import { appendFileSync, readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";

const webRoot = fileURLToPath(new URL("..", import.meta.url));
const nextDir = join(webRoot, ".next");

/**
 * The budgets, in KB gzip.
 *
 * These are ceilings, not targets — a ceiling that is never approached is a
 * ceiling nobody has to argue about, and a ceiling set exactly at today's number
 * fails on the next dependency bump for no real reason.
 *
 * `shared` is sized to sit above the React 19 + Next 16 runtime floor while still
 * being tripped by a single careless shared-graph import. The 34 KB `motion`
 * regression described above must fail this gate — if the measured baseline ever
 * creeps close enough that it would not, tighten this number rather than raising
 * it, because at that point the gate has stopped doing its job.
 */
const budgetsKb = {
  sharedApp: 155,
  polyfills: 45,
  total: 900,
  largestChunk: 220,
};

/**
 * Which budgets fail the build, and which only report.
 *
 * `sharedApp` is enforced, and its ceiling comes from a MEASUREMENT rather than a
 * guess: the baseline was 136.4 KB when this was written, so 155 KB leaves normal
 * dependency drift alone while still failing on the ~34 KB `motion` regression
 * this exists to catch (136 + 34 = 170, comfortably over).
 *
 * The first draft of this file guessed 130 KB and was simply wrong — the real
 * baseline was above it, so the gate would have failed on an untouched bundle.
 * That is the failure mode that gets budget checks deleted rather than fixed, so
 * these numbers are only ever set from a run, never from an expectation.
 *
 * `polyfills` is a fixed cost Next decides, not something this app controls, so it
 * is reported rather than enforced. `total` and `largestChunk` stay report-only
 * until someone decides what 13 lazily-loaded tools plus an admin graph should
 * legitimately weigh — that is a judgement, and a gate should not encode one
 * nobody has made.
 */
const enforced = {
  sharedApp: true,
  polyfills: false,
  total: false,
  largestChunk: false,
};

const kb = (bytes) => bytes / 1024;
const fmt = (bytes) => `${kb(bytes).toFixed(1)} KB`;

function gzipBytes(absPath) {
  return gzipSync(readFileSync(absPath), { level: 9 }).length;
}

function fail(message) {
  console.error(`\n✗ ${message}\n`);
  process.exit(1);
}

/*
 A missing build is a hard error, not a skip.

 A budget check that silently passes when there is nothing to check is worse than
 no budget check, because the green tick is read as "the bundle is fine".
*/
let manifest;
try {
  manifest = JSON.parse(readFileSync(join(nextDir, "build-manifest.json"), "utf8"));
} catch (cause) {
  fail(
    `No build found at ${relative(process.cwd(), nextDir)}.\n` +
      `  Run \`pnpm --dir apps/web build\` first.\n` +
      `  (${cause.message})`,
  );
}

/*
 Application chunks and polyfills are counted SEPARATELY.

 Lumping them together produces a number that matches nothing: Next's own "First
 Load JS shared by all" line excludes polyfills, so a combined figure cannot be
 compared against Next's output or against any published benchmark, and the 38 KB
 polyfill chunk swamps exactly the movement the gate is watching for.

 They are also different KINDS of cost. The app chunks are a consequence of what
 this codebase imports and are worth failing a build over. The polyfill bundle is
 Next's decision, changes when Next changes, and no commit here can shrink it.

 Each list is deduplicated, because a chunk counted twice inflates the total and
 would fail a bundle that is actually fine.
*/
const measure = (files) =>
  [...new Set(files ?? [])]
    .map((file) => ({ file, bytes: gzipBytes(join(nextDir, file)) }))
    .sort((a, b) => b.bytes - a.bytes);

const shared = measure(manifest.rootMainFiles);
const polyfills = measure(manifest.polyfillFiles);

if (shared.length === 0) {
  fail("build-manifest.json lists no rootMainFiles — the manifest format has changed.");
}

const sum = (entries) => entries.reduce((acc, entry) => acc + entry.bytes, 0);
const sharedTotal = sum(shared);
const polyfillTotal = sum(polyfills);

/** Every emitted client chunk, for the total and largest-chunk checks. */
function walkJs(dir) {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const abs = join(dir, entry.name);
    if (entry.isDirectory()) out.push(...walkJs(abs));
    // .map files are not served to browsers and would dwarf the real figures.
    else if (entry.name.endsWith(".js")) out.push(abs);
  }
  return out;
}

const staticChunks = join(nextDir, "static", "chunks");
const allChunks = statSync(staticChunks, { throwIfNoEntry: false })
  ? walkJs(staticChunks).map((abs) => ({
      file: relative(nextDir, abs),
      bytes: gzipBytes(abs),
    }))
  : [];

const total = allChunks.reduce((sum, entry) => sum + entry.bytes, 0);
const largest = allChunks.reduce(
  (max, entry) => (entry.bytes > max.bytes ? entry : max),
  { file: "(none)", bytes: 0 },
);

const checks = [
  {
    key: "sharedApp",
    name: "Shared app chunks (First Load JS)",
    actual: sharedTotal,
    budget: budgetsKb.sharedApp * 1024,
  },
  {
    key: "polyfills",
    name: "Polyfills",
    actual: polyfillTotal,
    budget: budgetsKb.polyfills * 1024,
  },
  { key: "total", name: "Total client JS", actual: total, budget: budgetsKb.total * 1024 },
  {
    key: "largestChunk",
    name: `Largest chunk — ${largest.file}`,
    actual: largest.bytes,
    budget: budgetsKb.largestChunk * 1024,
  },
];

const rows = checks.map((check) => {
  const pct = (check.actual / check.budget) * 100;
  const over = check.actual > check.budget;
  const enforcing = enforced[check.key];
  return {
    ...check,
    pct,
    enforcing,
    // Only an enforced breach fails the build. An unenforced one still gets a
    // visible mark, so it is impossible to look at a green run and conclude the
    // number was fine when nobody was checking it.
    over: over && enforcing,
    mark: over ? (enforcing ? "✗" : "!") : pct > 90 ? "!" : "✓",
  };
});

console.log("\nBundle budget (gzip, level 9)\n");
for (const row of rows) {
  console.log(
    `  ${row.mark} ${row.name.padEnd(44)} ${fmt(row.actual).padStart(10)} / ${fmt(row.budget).padStart(10)}  ${String(`${row.pct.toFixed(0)}%`).padStart(5)}${row.enforcing ? "" : "   (report only)"}`,
  );
}

console.log("\n  Shared app chunk breakdown:");
for (const entry of shared) {
  console.log(`    ${fmt(entry.bytes).padStart(10)}  ${entry.file}`);
}
console.log("");

/*
 The same table into the workflow summary.

 A budget that only exists in a collapsed log step is a budget nobody reads until
 it fails. On the summary page the number is visible on every run, so a steady
 climb toward the ceiling is noticed before it becomes a failure.
*/
if (process.env.GITHUB_STEP_SUMMARY) {
  const lines = [
    "### Bundle budget",
    "",
    "| | Check | Actual | Budget | Used | |",
    "|---|---|---:|---:|---:|---|",
    ...rows.map(
      (row) =>
        `| ${row.mark} | ${row.name} | ${fmt(row.actual)} | ${fmt(row.budget)} | ${row.pct.toFixed(0)}% | ${row.enforcing ? "enforced" : "report only"} |`,
    ),
    "",
    "<details><summary>Shared app chunk breakdown</summary>",
    "",
    "| Chunk | gzip |",
    "|---|---:|",
    ...shared.map((entry) => `| \`${entry.file}\` | ${fmt(entry.bytes)} |`),
    "",
    "</details>",
    "",
  ];
  appendFileSync(process.env.GITHUB_STEP_SUMMARY, lines.join("\n"));
}

const breached = rows.filter((row) => row.over);
if (breached.length > 0) {
  fail(
    `${breached.length} bundle budget${breached.length > 1 ? "s" : ""} exceeded:\n` +
      breached
        .map((row) => `  - ${row.name}: ${fmt(row.actual)} > ${fmt(row.budget)}`)
        .join("\n") +
      `\n\n  If the growth is intentional, raise the number in scripts/bundle-budget.mjs\n` +
      `  in the same commit, so the increase is reviewed rather than discovered.`,
  );
}

console.log("✓ within budget\n");
