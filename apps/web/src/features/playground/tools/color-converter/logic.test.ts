import { describe, expect, it } from "vitest";
import { converter, formatHex, parse as parseCulori } from "culori";
import {
  contrastRatio,
  inSrgbGamut,
  judgeContrast,
  maxChroma,
  oklchToRgb,
  parseColor,
  rgbToHsl,
  rgbToOklch,
  hslToRgb,
  black,
  white,
} from "./logic";

/**
 * The colour maths, checked against culori.
 *
 * These conversions are hand-written so they do not ship to the browser — culori
 * would be another 40 KB in a lazily-loaded tool for arithmetic that is a pair of
 * fixed matrices. But "I typed the matrix correctly" is not something to take on
 * faith, so the test suite compares every function against culori, which stays a
 * devDependency.
 *
 * That is a better arrangement than shipping the library: the reference
 * implementation runs in CI, and the browser gets sixty lines.
 */

const toOklch = converter("oklch");
const toRgb = converter("rgb");

/** Sample colours spanning the space, plus the ones this project actually uses. */
const samples = [
  "#006295", // THE brand colour
  "#000000",
  "#ffffff",
  "#ff0000",
  "#00ff00",
  "#0000ff",
  "#7b8187", // placeholder text
  "#23282d", // decorative border
  "#f1f4f6", // foreground
  "#4ea4dd", // brand-fg
  "#123456",
  "#fedcba",
];

describe("rgbToOklch matches culori", () => {
  for (const hex of samples) {
    it(hex, () => {
      const parsed = parseColor(hex);
      expect(parsed.ok).toBe(true);
      if (!parsed.ok) return;

      const mine = rgbToOklch(parsed.value.rgb);
      const theirs = toOklch(parseCulori(hex))!;

      expect(mine.l).toBeCloseTo(theirs.l, 4);
      expect(mine.c).toBeCloseTo(theirs.c, 4);

      // Hue is undefined for achromatic colours — culori reports NaN, and any
      // value is equally correct — so it is only compared when chroma is real.
      if (mine.c > 0.001) {
        expect(mine.h).toBeCloseTo(theirs.h ?? 0, 1);
      }
    });
  }
});

describe("oklchToRgb matches culori", () => {
  for (const hex of samples) {
    it(hex, () => {
      const oklch = toOklch(parseCulori(hex))!;
      const mine = oklchToRgb({ l: oklch.l, c: oklch.c, h: oklch.h ?? 0 });
      const theirs = toRgb(oklch)!;

      // Within one 8-bit step. The two implementations round at different points
      // in the pipeline, and a difference of 1/255 is not visible.
      expect(mine.r).toBeCloseTo(theirs.r * 255, -0.5);
      expect(mine.g).toBeCloseTo(theirs.g * 255, -0.5);
      expect(mine.b).toBeCloseTo(theirs.b * 255, -0.5);
    });
  }
});

describe("round trips", () => {
  it("rgb → oklch → rgb returns the original", () => {
    for (const hex of samples) {
      const parsed = parseColor(hex);
      if (!parsed.ok) throw new Error(`could not parse ${hex}`);

      const back = oklchToRgb(rgbToOklch(parsed.value.rgb));
      // Exact, because both ends are integers and the intermediate is lossless
      // within an 8-bit channel.
      expect(
        formatHex({ mode: "rgb", r: back.r / 255, g: back.g / 255, b: back.b / 255 }),
      ).toBe(hex);
    }
  });

  it("rgb → hsl → rgb returns the original", () => {
    for (const hex of samples) {
      const parsed = parseColor(hex);
      if (!parsed.ok) throw new Error(`could not parse ${hex}`);

      const back = hslToRgb(rgbToHsl(parsed.value.rgb));
      expect(back.r).toBeCloseTo(parsed.value.rgb.r, -0.5);
      expect(back.g).toBeCloseTo(parsed.value.rgb.g, -0.5);
      expect(back.b).toBeCloseTo(parsed.value.rgb.b, -0.5);
    }
  });
});

describe("parseColor", () => {
  it("reads every notation", () => {
    const forms = [
      "#006295",
      "006295",
      "#06295F".slice(0, 4), // #062 — the 3-digit form
      "rgb(0 98 149)",
      "rgb(0, 98, 149)",
      "hsl(210 100% 29%)",
      "oklch(0.475 0.112 241.67)",
      "oklch(47.5% 0.112 241.67)",
    ];
    for (const form of forms) {
      expect(parseColor(form).ok, form).toBe(true);
    }
  });

  it("treats a percentage lightness as a percentage", () => {
    // oklch(47.5% …) and oklch(0.475 …) are the same colour. A parser that
    // ignores the unit is out by a factor of 100 and returns white.
    const percent = parseColor("oklch(47.5% 0.112 241.67)");
    const decimal = parseColor("oklch(0.475 0.112 241.67)");
    expect(percent.ok && decimal.ok).toBe(true);
    if (!percent.ok || !decimal.ok) return;
    expect(percent.value.rgb).toEqual(decimal.value.rgb);
  });

  it("reads alpha from an 8-digit hex", () => {
    const parsed = parseColor("#00629580");
    expect(parsed.ok).toBe(true);
    if (!parsed.ok) return;
    expect(parsed.value.alpha).toBeCloseTo(0.502, 2);
  });

  it("rejects hex lengths that are not 3, 4, 6 or 8", () => {
    // 5 and 7 digits are not legal CSS. Accepting them silently produces a
    // colour the author did not write.
    for (const bad of ["#12345", "#1234567", "#12", "#1"]) {
      expect(parseColor(bad).ok, bad).toBe(false);
    }
  });

  it("rejects nonsense with a message naming the accepted forms", () => {
    const result = parseColor("not a colour");
    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.error).toContain("#006295");
  });
});

describe("contrast", () => {
  it("black on white is 21:1, the maximum", () => {
    expect(contrastRatio(black, white)).toBeCloseTo(21, 5);
  });

  it("a colour against itself is 1:1", () => {
    expect(contrastRatio(white, white)).toBeCloseTo(1, 5);
  });

  it("is symmetric", () => {
    const a = { r: 0, g: 98, b: 149 };
    expect(contrastRatio(a, white)).toBeCloseTo(contrastRatio(white, a), 10);
  });

  /**
   * The measurements that shaped this entire site's palette — pinned here as the
   * authoritative figures.
   *
   * WRITING THIS TEST CORRECTED THE DOCUMENTATION. The value had been quoted as
   * 2.98:1 in ARCHITECTURE.md and in a blog post, and as 3.00:1 in theme.css. The
   * real ratio against --background is 3.08:1, and the difference matters: 2.98
   * fails the 3:1 non-text floor and 3.08 scrapes past it. The claim "it fails
   * even the non-text minimum" was true of the CARD surface and not of the page
   * background, and had been generalised to both.
   *
   * The conclusion is unchanged and is in fact sharper: the colour sits so close
   * to the 3:1 line that whether it passes depends on which surface it is on,
   * which is exactly why it cannot be a general-purpose foreground.
   */
  it("reproduces the brand colour's measurements", () => {
    const brand = { r: 0, g: 98, b: 149 };
    const background = { r: 3, g: 6, b: 9 }; // --background, oklch(0.118 0.012 248)
    const card = { r: 15, g: 19, b: 24 }; // --card, oklch(0.185 0.012 248)

    expect(contrastRatio(brand, white)).toBeCloseTo(6.6, 1);
    expect(contrastRatio(brand, background)).toBeCloseTo(3.08, 2);
    expect(contrastRatio(brand, card)).toBeCloseTo(2.82, 2);

    // As a fill with white ink: comfortably AA.
    expect(judgeContrast(brand, white).aa).toBe(true);

    // As text: fails on both surfaces, which is the point.
    expect(judgeContrast(brand, background).aa).toBe(false);
    expect(judgeContrast(brand, card).aa).toBe(false);

    // Against the 3:1 non-text floor the two surfaces DISAGREE — and that is the
    // finding. A focus ring in this colour would be legal on the page and illegal
    // on a card, which is not a distinction any component can be trusted to make.
    expect(judgeContrast(brand, background).nonText).toBe(true);
    expect(judgeContrast(brand, card).nonText).toBe(false);
  });

  it("classifies the WCAG thresholds", () => {
    const verdict = judgeContrast({ r: 78, g: 164, b: 221 }, { r: 3, g: 6, b: 9 });
    expect(verdict.ratio).toBeGreaterThan(7);
    expect(verdict.aaa).toBe(true);
    expect(verdict.aa).toBe(true);
    expect(verdict.nonText).toBe(true);
  });
});

describe("gamut", () => {
  it("accepts a colour that is in sRGB", () => {
    expect(inSrgbGamut({ l: 0.475, c: 0.112, h: 241.67 })).toBe(true);
  });

  it("rejects a chroma no display can show", () => {
    expect(inSrgbGamut({ l: 0.475, c: 0.4, h: 241.67 })).toBe(false);
  });

  /**
   * The gamut-wall finding, pinned.
   *
   * At the brand colour's lightness and hue, the maximum displayable chroma is
   * about 0.1126 — and the brand sits at 0.112. There was never any headroom to
   * "make it pop" by saturating it, which is the fact the whole three-token
   * accent system follows from.
   */
  it("confirms the brand colour is at the sRGB gamut wall", () => {
    const limit = maxChroma(0.475, 241.67);
    expect(limit).toBeCloseTo(0.1126, 3);
    expect(0.112 / limit).toBeGreaterThan(0.99);
  });
});
