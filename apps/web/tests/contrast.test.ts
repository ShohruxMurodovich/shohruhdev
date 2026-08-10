/**
 * Contrast enforcement for the design system.
 *
 * This test exists because the accent colour is genuinely difficult. #006295 is
 * 3.00:1 on the dark background — it scrapes the non-text floor and fails text
 * legibility outright. The token system solves that by splitting the accent into
 * three roles, and this file is what stops someone (including a future me)
 * "simplifying" it back into one `--primary` six months from now.
 *
 * It parses the real theme.css rather than a duplicated table of values. A test
 * asserting against its own copy of the palette proves only that the copy is
 * self-consistent; this one fails if the shipped CSS drifts.
 */

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { converter, parse, type Oklch } from "culori";

const THEME_PATH = join(import.meta.dirname, "..", "src", "styles", "theme.css");
const css = readFileSync(THEME_PATH, "utf8");

const toRgb = converter("rgb");

/** WCAG 2.x relative luminance. */
function luminance(color: string): number {
  const rgb = toRgb(parse(color));
  if (!rgb) throw new Error(`unparseable colour: ${color}`);
  const lin = (v: number) =>
    v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  return 0.2126 * lin(rgb.r) + 0.7152 * lin(rgb.g) + 0.0722 * lin(rgb.b);
}

/** WCAG 2.x contrast ratio, 1–21. */
function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

/**
 * Extract a custom property from a specific CSS block.
 *
 * Scoped by block because --background is declared three times — once in :root
 * (dark) and once in .light — and a naive global regex silently returns whichever
 * happens to appear first, testing one mode twice and the other never.
 */
function tokenFrom(selector: string, prop: string): string {
  const blockRe = new RegExp(
    `${selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}\\s*\\{([\\s\\S]*?)\\n\\}`,
    "m",
  );
  const block = css.match(blockRe);
  if (!block) throw new Error(`no CSS block found for selector ${selector}`);

  const propRe = new RegExp(`^\\s*${prop}:\\s*([^;]+);`, "m");
  const found = block[1].match(propRe);
  if (!found) throw new Error(`${prop} not found in ${selector}`);
  return found[1].trim();
}

/**
 * Resolve a token to a concrete colour, following var() indirection.
 *
 * Tokens reference each other (`--brand: var(--color-brand-700)`), so a
 * one-level lookup would compare the literal string "var(--color-brand-700)"
 * and throw. Depth is capped to surface an accidental cycle as a clear error
 * instead of a stack overflow.
 */
function resolve(selector: string, prop: string, depth = 0): string {
  if (depth > 8) throw new Error(`var() chain too deep resolving ${prop}`);

  const raw = tokenFrom(selector, prop);
  const varMatch = raw.match(/^var\((--[a-z0-9-]+)\)$/i);
  if (!varMatch) return raw;

  const target = varMatch[1];
  // Ramp values live in @theme; semantic values in :root / .light.
  const source = target.startsWith("--color-") ? "@theme" : selector;
  return resolve(source, target, depth + 1);
}

/**
 * Flatten a translucent colour over an opaque backdrop.
 *
 * WCAG ratios are only meaningful between opaque colours. A glass surface at 72%
 * opacity has to be composited before it can be measured, or the alpha is
 * silently ignored and the result looks better than it is.
 */
function flatten(fg: string, bg: string): string {
  const f = toRgb(parse(fg));
  const b = toRgb(parse(bg));
  if (!f || !b) throw new Error(`unparseable: ${fg} over ${bg}`);
  const a = f.alpha ?? 1;
  return `rgb(${[
    (f.r * a + b.r * (1 - a)) * 255,
    (f.g * a + b.g * (1 - a)) * 255,
    (f.b * a + b.b * (1 - a)) * 255,
  ]
    .map((v) => Math.round(v))
    .join(" ")})`;
}

/** WCAG 2.2 thresholds. */
const AA_TEXT = 4.5;
const AA_LARGE = 3.0;
const AA_NON_TEXT = 3.0; // SC 1.4.11 — UI components and graphical objects
const AAA_TEXT = 7.0;

describe("brand accent — the #006295 problem", () => {
  it("preserves the brand hex exactly at brand-700", () => {
    const brand = resolve("@theme", "--color-brand-700");
    const o = converter("oklch")(parse(brand)) as Oklch;
    // If someone nudges the ramp, the brand identity is the first casualty and
    // the least likely thing to be noticed in review.
    expect(o.l).toBeCloseTo(0.475, 3);
    expect(o.c).toBeCloseTo(0.112, 3);
    expect(o.h).toBeCloseTo(241.67, 1);
  });

  it("documents that the raw brand FAILS as text on dark — this is why roles are split", () => {
    const brand = resolve(":root", "--brand");
    const bg = resolve(":root", "--background");
    const card = resolve(":root", "--card");

    // Asserting the failure on purpose. If a future change made the raw brand
    // legible as text, the three-role split would be unnecessary complexity —
    // and this test would tell us, instead of the complexity outliving its
    // reason and looking arbitrary.
    expect(contrast(brand, bg)).toBeLessThan(AA_TEXT);
    expect(contrast(brand, card)).toBeLessThan(AA_NON_TEXT);
  });

  it("brand fill carries white ink at AA", () => {
    const brand = resolve(":root", "--brand");
    const ink = resolve(":root", "--brand-foreground");
    expect(contrast(ink, brand)).toBeGreaterThanOrEqual(AA_TEXT);
  });

  it("brand-fg reaches AAA on the page background and AA on every surface", () => {
    const fg = resolve(":root", "--brand-fg");

    // AAA on the page background, where most accent text actually sits.
    expect(contrast(fg, resolve(":root", "--background"))).toBeGreaterThanOrEqual(
      AAA_TEXT,
    );

    // Elevated surfaces reduce the ratio (6.84:1 card, 6.62:1 popover). Demanding
    // AAA there would mean lightening the accent past the point where it still
    // reads as this brand — so AA is the honest bar, asserted rather than assumed.
    for (const surface of ["--surface", "--card", "--popover", "--inset"]) {
      expect(
        contrast(fg, resolve(":root", surface)),
        `--brand-fg on ${surface}`,
      ).toBeGreaterThanOrEqual(AA_TEXT);
    }
  });

  it("ring clears the non-text threshold on every dark surface", () => {
    const ring = resolve(":root", "--ring");
    for (const surface of ["--background", "--surface", "--card", "--popover"]) {
      expect(
        contrast(ring, resolve(":root", surface)),
        `--ring on ${surface}`,
      ).toBeGreaterThanOrEqual(AA_NON_TEXT);
    }
  });
});

describe("text legibility", () => {
  const surfaces = ["--background", "--surface", "--card", "--popover", "--inset"];

  for (const mode of [":root", ".light"] as const) {
    const label = mode === ":root" ? "dark" : "light";

    it(`${label}: foreground passes AA on every surface`, () => {
      const fg = resolve(mode, "--foreground");
      for (const s of surfaces) {
        let bg: string;
        try {
          bg = resolve(mode, s);
        } catch {
          continue; // light mode does not redeclare every surface
        }
        expect(
          contrast(fg, bg),
          `--foreground on ${s} (${label})`,
        ).toBeGreaterThanOrEqual(AA_TEXT);
      }
    });

    it(`${label}: muted-foreground passes AA — not just "close enough"`, () => {
      const muted = resolve(mode, "--muted-foreground");
      const bg = resolve(mode, "--background");
      const card = resolve(mode, "--card");
      expect(contrast(muted, bg)).toBeGreaterThanOrEqual(AA_TEXT);
      expect(contrast(muted, card)).toBeGreaterThanOrEqual(AA_TEXT);
    });

    it(`${label}: subtle-foreground still passes AA`, () => {
      // The one most systems get wrong. "Subtle" is routinely set around 3.5:1,
      // which quietly fails AA on every caption, timestamp and helper text on
      // the site — the highest-volume small text there is.
      const subtle = resolve(mode, "--subtle-foreground");
      const card = resolve(mode, "--card");
      expect(contrast(subtle, card)).toBeGreaterThanOrEqual(AA_TEXT);
    });
  }
});

describe("borders — the 1.4.11 distinction", () => {
  it("border-control passes the non-text threshold (inputs, checkboxes, selects)", () => {
    for (const mode of [":root", ".light"] as const) {
      const control = resolve(mode, "--border-control");
      const bg = resolve(mode, "--background");
      const card = resolve(mode, "--card");
      expect(
        contrast(control, bg),
        `control border on bg (${mode})`,
      ).toBeGreaterThanOrEqual(AA_NON_TEXT);
      expect(
        contrast(control, card),
        `control border on card (${mode})`,
      ).toBeGreaterThanOrEqual(AA_NON_TEXT);
    }
  });

  it("decorative border is deliberately below threshold and must stay separate", () => {
    // Not a bug. A hairline divider is exempt under 1.4.11 as pure decoration,
    // and raising it to 3:1 makes the UI look caged. The failure mode this
    // guards against is someone deleting --border-control and pointing inputs
    // at --border because "we already have a border token".
    const decorative = resolve(":root", "--border");
    const control = resolve(":root", "--border-control");
    expect(decorative).not.toBe(control);
    expect(contrast(decorative, resolve(":root", "--background"))).toBeLessThan(
      AA_NON_TEXT,
    );
  });
});

describe("status colours — text and fill are not interchangeable", () => {
  const pairs = [
    ["--color-success-text", "--color-success-fill"],
    ["--color-warning-text", "--color-warning-fill"],
    ["--color-danger-text", "--color-danger-fill"],
    ["--color-info-text", "--color-info-fill"],
  ] as const;

  it("text variants are legible on dark surfaces", () => {
    const bg = resolve(":root", "--background");
    const card = resolve(":root", "--card");
    for (const [text] of pairs) {
      const c = resolve("@theme", text);
      expect(contrast(c, bg), `${text} on bg`).toBeGreaterThanOrEqual(AA_TEXT);
      expect(contrast(c, card), `${text} on card`).toBeGreaterThanOrEqual(AA_TEXT);
    }
  });

  it("fill variants carry white ink at AA", () => {
    const white = "#ffffff";
    for (const [, fill] of pairs) {
      const c = resolve("@theme", fill);
      expect(contrast(white, c), `white on ${fill}`).toBeGreaterThanOrEqual(AA_TEXT);
    }
  });

  it("a text variant is NOT safe as a fill — the reason both exist", () => {
    // #ea6a64 is a perfectly good danger text colour at 6.36:1 on dark, and
    // white on it is only 3.41:1. Using it for a solid destructive button is the
    // single most common status-colour mistake.
    const dangerText = resolve("@theme", "--color-danger-text");
    expect(contrast("#ffffff", dangerText)).toBeLessThan(AA_TEXT);
  });
});

describe("glass surfaces measured composited, not nominally", () => {
  it("keeps foreground and accent legible through the header blur", () => {
    const bg = resolve(":root", "--background");
    const glass = resolve(":root", "--glass-bg");
    // The glass sits over scrolled page content, so the page background is the
    // realistic worst case behind it.
    const composited = flatten(glass, bg);

    expect(
      contrast(resolve(":root", "--foreground"), composited),
      "--foreground through glass",
    ).toBeGreaterThanOrEqual(AA_TEXT);
    expect(
      contrast(resolve(":root", "--brand-fg"), composited),
      "--brand-fg through glass",
    ).toBeGreaterThanOrEqual(AA_LARGE);
  });

  it("brand-subtle badge surface carries accent text", () => {
    const card = resolve(":root", "--card");
    const badge = flatten(resolve(":root", "--brand-subtle"), card);
    expect(
      contrast(resolve(":root", "--brand-fg"), badge),
      "--brand-fg on --brand-subtle over card",
    ).toBeGreaterThanOrEqual(AA_TEXT);
  });
});

describe("chart series are distinguishable, not merely different", () => {
  it("separates adjacent series by hue, not lightness alone", () => {
    const toOklch = converter("oklch");
    const series = [1, 2, 3, 4, 5].map((n) => {
      const c = toOklch(parse(resolve(":root", `--chart-${n}`))) as Oklch;
      return { n, h: c.h ?? 0, l: c.l };
    });

    // Hue spacing is what makes a series readable under deuteranopia and
    // protanopia. A five-series palette separated only by lightness — or worse,
    // five blues — is unusable for roughly 8% of men.
    for (let i = 0; i < series.length; i++) {
      for (let j = i + 1; j < series.length; j++) {
        const raw = Math.abs(series[i].h - series[j].h);
        const dist = Math.min(raw, 360 - raw);
        expect(
          dist,
          `chart-${series[i].n} vs chart-${series[j].n} hue distance`,
        ).toBeGreaterThan(25);
      }
    }
  });

  it("every series is legible against the card surface", () => {
    const card = resolve(":root", "--card");
    for (const n of [1, 2, 3, 4, 5]) {
      expect(
        contrast(resolve(":root", `--chart-${n}`), card),
        `--chart-${n} on card`,
      ).toBeGreaterThanOrEqual(AA_LARGE);
    }
  });
});

describe("selection", () => {
  it("selected text stays readable", () => {
    for (const mode of [":root", ".light"] as const) {
      const bg = resolve(mode, "--background");
      const selBg = flatten(resolve(mode, "--selection-bg"), bg);
      const selFg = resolve(mode, "--selection-fg");
      expect(contrast(selFg, selBg), `selection (${mode})`).toBeGreaterThanOrEqual(
        AA_TEXT,
      );
    }
  });
});
