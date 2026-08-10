/**
 * Colour conversion and contrast.
 *
 * Hand-written rather than pulling culori into the browser bundle: the conversions
 * are fixed matrices and about sixty lines, and this project already needed them
 * once — the accent palette in theme.css was chosen with exactly this arithmetic.
 * culori stays a devDependency, and the tests check every function here against it,
 * which is stronger evidence than shipping it would have been.
 *
 * Pure: no DOM, no React.
 */

export type Rgb = { r: number; g: number; b: number };
export type Hsl = { h: number; s: number; l: number };
export type Oklch = { l: number; c: number; h: number };

// ---------------------------------------------------------------------------
// parsing
// ---------------------------------------------------------------------------

export type ParsedColor = { rgb: Rgb; alpha: number; format: string };
export type ParseResult = { ok: true; value: ParsedColor } | { ok: false; error: string };

/** Parse hex, rgb(), hsl() or oklch(). */
export function parseColor(input: string): ParseResult {
  const text = input.trim().toLowerCase();
  if (text === "") return { ok: false, error: "Enter a colour." };

  const hex = parseHex(text);
  if (hex) return { ok: true, value: { ...hex, format: "hex" } };

  const rgb = parseFunctional(text, "rgb");
  if (rgb) {
    const [r, g, b] = rgb.values;
    return {
      ok: true,
      value: {
        rgb: { r: clamp(r, 0, 255), g: clamp(g, 0, 255), b: clamp(b, 0, 255) },
        alpha: rgb.alpha,
        format: "rgb",
      },
    };
  }

  const hsl = parseFunctional(text, "hsl");
  if (hsl) {
    const [h, s, l] = hsl.values;
    return {
      ok: true,
      value: { rgb: hslToRgb({ h, s, l }), alpha: hsl.alpha, format: "hsl" },
    };
  }

  const oklch = parseFunctional(text, "oklch");
  if (oklch) {
    const [l, c, h] = oklch.values;
    // CSS allows the lightness as a percentage; oklch(47.5% …) and oklch(0.475 …)
    // are the same colour, and a parser that ignores the difference is out by 100×.
    const lightness = oklch.percent[0] ? l / 100 : l;
    return {
      ok: true,
      value: {
        rgb: oklchToRgb({ l: lightness, c, h }),
        alpha: oklch.alpha,
        format: "oklch",
      },
    };
  }

  return {
    ok: false,
    error: `Could not read ${JSON.stringify(input.trim())}. Try #006295, rgb(0 98 149), hsl(210 100% 29%) or oklch(0.475 0.112 241.67).`,
  };
}

function parseHex(text: string): { rgb: Rgb; alpha: number } | undefined {
  const match = /^#?([0-9a-f]{3,8})$/.exec(text);
  if (!match) return undefined;

  const hex = match[1];
  // 3, 4, 6 and 8 digits are all legal; 5 and 7 are not, and accepting them would
  // silently produce a colour the author did not write.
  if (![3, 4, 6, 8].includes(hex.length)) return undefined;

  const expand = (value: string) =>
    hex.length <= 4 ? Number.parseInt(value + value, 16) : Number.parseInt(value, 16);
  const size = hex.length <= 4 ? 1 : 2;

  const r = expand(hex.slice(0, size));
  const g = expand(hex.slice(size, size * 2));
  const b = expand(hex.slice(size * 2, size * 3));
  const alphaHex = hex.slice(size * 3, size * 4);
  const alpha = alphaHex ? expand(alphaHex) / 255 : 1;

  return { rgb: { r, g, b }, alpha };
}

/** Parse `name(a b c / alpha)` and the legacy `name(a, b, c)`. */
function parseFunctional(
  text: string,
  name: string,
): { values: number[]; alpha: number; percent: boolean[] } | undefined {
  const match = new RegExp(`^${name}a?\\(([^)]*)\\)$`).exec(text);
  if (!match) return undefined;

  const [body, alphaPart] = match[1].split("/");
  const parts = body
    .trim()
    .split(/[\s,]+/)
    .filter(Boolean);
  if (parts.length < 3) return undefined;

  const percent = parts.map((part) => part.endsWith("%"));
  const values = parts.slice(0, 3).map((part) => {
    const numeric = Number.parseFloat(part);
    if (!Number.isFinite(numeric)) return Number.NaN;
    // A percentage in an rgb() means 0–100 maps to 0–255.
    return name === "rgb" && part.endsWith("%") ? (numeric / 100) * 255 : numeric;
  });
  if (values.some(Number.isNaN)) return undefined;

  const alphaText = (alphaPart ?? parts[3] ?? "1").trim();
  const alpha = alphaText.endsWith("%")
    ? Number.parseFloat(alphaText) / 100
    : Number.parseFloat(alphaText);

  return { values, alpha: Number.isFinite(alpha) ? clamp(alpha, 0, 1) : 1, percent };
}

// ---------------------------------------------------------------------------
// conversion
// ---------------------------------------------------------------------------

export function rgbToHex({ r, g, b }: Rgb, alpha = 1): string {
  const channel = (value: number) =>
    Math.round(clamp(value, 0, 255))
      .toString(16)
      .padStart(2, "0");
  const base = `#${channel(r)}${channel(g)}${channel(b)}`;
  return alpha >= 1 ? base : base + channel(alpha * 255);
}

export function rgbToHsl({ r, g, b }: Rgb): Hsl {
  const rn = r / 255;
  const gn = g / 255;
  const bn = b / 255;

  const max = Math.max(rn, gn, bn);
  const min = Math.min(rn, gn, bn);
  const delta = max - min;
  const l = (max + min) / 2;

  if (delta === 0) return { h: 0, s: 0, l: l * 100 };

  const s = delta / (1 - Math.abs(2 * l - 1));
  let h: number;
  if (max === rn) h = ((gn - bn) / delta) % 6;
  else if (max === gn) h = (bn - rn) / delta + 2;
  else h = (rn - gn) / delta + 4;

  h *= 60;
  if (h < 0) h += 360;

  return { h, s: s * 100, l: l * 100 };
}

export function hslToRgb({ h, s, l }: Hsl): Rgb {
  const sn = s / 100;
  const ln = l / 100;

  const c = (1 - Math.abs(2 * ln - 1)) * sn;
  const hp = (((h % 360) + 360) % 360) / 60;
  const x = c * (1 - Math.abs((hp % 2) - 1));
  const m = ln - c / 2;

  const [r, g, b] =
    hp < 1
      ? [c, x, 0]
      : hp < 2
        ? [x, c, 0]
        : hp < 3
          ? [0, c, x]
          : hp < 4
            ? [0, x, c]
            : hp < 5
              ? [x, 0, c]
              : [c, 0, x];

  return {
    r: Math.round((r + m) * 255),
    g: Math.round((g + m) * 255),
    b: Math.round((b + m) * 255),
  };
}

/**
 * sRGB → OKLCH.
 *
 * Björn Ottosson's Oklab, via the linear-sRGB → LMS matrix, a cube root, and the
 * LMS → Lab matrix. The cube root is what makes Oklab perceptually uniform, and it
 * is why a lightness change in OKLCH looks like a lightness change while the same
 * change in HSL does not.
 */
export function rgbToOklch({ r, g, b }: Rgb): Oklch {
  const lr = srgbToLinear(r / 255);
  const lg = srgbToLinear(g / 255);
  const lb = srgbToLinear(b / 255);

  const l = 0.4122214708 * lr + 0.5363325363 * lg + 0.0514459929 * lb;
  const m = 0.2119034982 * lr + 0.6806995451 * lg + 0.1073969566 * lb;
  const s = 0.0883024619 * lr + 0.2817188376 * lg + 0.6299787005 * lb;

  const l_ = Math.cbrt(l);
  const m_ = Math.cbrt(m);
  const s_ = Math.cbrt(s);

  const okL = 0.2104542553 * l_ + 0.793617785 * m_ - 0.0040720468 * s_;
  const okA = 1.9779984951 * l_ - 2.428592205 * m_ + 0.4505937099 * s_;
  const okB = 0.0259040371 * l_ + 0.7827717662 * m_ - 0.808675766 * s_;

  const chroma = Math.sqrt(okA * okA + okB * okB);
  let hue = (Math.atan2(okB, okA) * 180) / Math.PI;
  if (hue < 0) hue += 360;

  return { l: okL, c: chroma, h: chroma < 1e-6 ? 0 : hue };
}

/** OKLCH → sRGB, clamped into gamut. */
export function oklchToRgb({ l, c, h }: Oklch): Rgb {
  const hr = (h * Math.PI) / 180;
  const okA = c * Math.cos(hr);
  const okB = c * Math.sin(hr);

  const l_ = l + 0.3963377774 * okA + 0.2158037573 * okB;
  const m_ = l - 0.1055613458 * okA - 0.0638541728 * okB;
  const s_ = l - 0.0894841775 * okA - 1.291485548 * okB;

  const lc = l_ * l_ * l_;
  const mc = m_ * m_ * m_;
  const sc = s_ * s_ * s_;

  const lr = 4.0767416621 * lc - 3.3077115913 * mc + 0.2309699292 * sc;
  const lg = -1.2684380046 * lc + 2.6097574011 * mc - 0.3413193965 * sc;
  const lb = -0.0041960863 * lc - 0.7034186147 * mc + 1.707614701 * sc;

  return {
    // Clamped, not wrapped: an out-of-gamut OKLCH has no sRGB equivalent, and
    // clipping to the nearest displayable colour is what a browser does too.
    r: Math.round(clamp(linearToSrgb(lr) * 255, 0, 255)),
    g: Math.round(clamp(linearToSrgb(lg) * 255, 0, 255)),
    b: Math.round(clamp(linearToSrgb(lb) * 255, 0, 255)),
  };
}

function srgbToLinear(value: number): number {
  return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
}

function linearToSrgb(value: number): number {
  return value <= 0.0031308 ? value * 12.92 : 1.055 * value ** (1 / 2.4) - 0.055;
}

/**
 * Whether an OKLCH triple actually fits in sRGB.
 *
 * The reason this matters — and the reason this site's accent needed three tokens
 * rather than one — is that a large part of OKLCH space is not displayable. A
 * colour that clips is not the colour you asked for.
 */
export function inSrgbGamut({ l, c, h }: Oklch): boolean {
  const hr = (h * Math.PI) / 180;
  const okA = c * Math.cos(hr);
  const okB = c * Math.sin(hr);

  const l_ = l + 0.3963377774 * okA + 0.2158037573 * okB;
  const m_ = l - 0.1055613458 * okA - 0.0638541728 * okB;
  const s_ = l - 0.0894841775 * okA - 1.291485548 * okB;

  const lc = l_ ** 3;
  const mc = m_ ** 3;
  const sc = s_ ** 3;

  const channels = [
    4.0767416621 * lc - 3.3077115913 * mc + 0.2309699292 * sc,
    -1.2684380046 * lc + 2.6097574011 * mc - 0.3413193965 * sc,
    -0.0041960863 * lc - 0.7034186147 * mc + 1.707614701 * sc,
  ];
  // A small tolerance, because the round trip is floating point and an exact
  // boundary colour would otherwise flap between in and out of gamut.
  return channels.every((value) => value >= -0.0001 && value <= 1.0001);
}

/** The largest chroma that still fits in sRGB at this lightness and hue. */
export function maxChroma(l: number, h: number): number {
  // Bisection over 0.0–0.5. Oklab chroma never exceeds ~0.37 for sRGB, so the
  // upper bound is generous, and 20 iterations resolves to about 5e-7.
  let low = 0;
  let high = 0.5;
  for (let i = 0; i < 20; i++) {
    const mid = (low + high) / 2;
    if (inSrgbGamut({ l, c: mid, h })) low = mid;
    else high = mid;
  }
  return low;
}

// ---------------------------------------------------------------------------
// contrast
// ---------------------------------------------------------------------------

/** WCAG 2.x relative luminance. */
export function relativeLuminance({ r, g, b }: Rgb): number {
  const [lr, lg, lb] = [r, g, b].map((channel) => srgbToLinear(channel / 255));
  return 0.2126 * lr + 0.7152 * lg + 0.0722 * lb;
}

/** WCAG 2.x contrast ratio, 1–21. */
export function contrastRatio(a: Rgb, b: Rgb): number {
  const la = relativeLuminance(a);
  const lb = relativeLuminance(b);
  const lighter = Math.max(la, lb);
  const darker = Math.min(la, lb);
  return (lighter + 0.05) / (darker + 0.05);
}

export type ContrastVerdict = {
  ratio: number;
  /** 4.5:1 — body text. */
  aa: boolean;
  /** 3:1 — 18pt or 14pt bold. */
  aaLarge: boolean;
  /** 7:1 — enhanced. */
  aaa: boolean;
  /** 3:1 — borders, icons, focus rings. WCAG 1.4.11. */
  nonText: boolean;
};

export function judgeContrast(a: Rgb, b: Rgb): ContrastVerdict {
  const ratio = contrastRatio(a, b);
  return {
    ratio,
    aa: ratio >= 4.5,
    aaLarge: ratio >= 3,
    aaa: ratio >= 7,
    nonText: ratio >= 3,
  };
}

// ---------------------------------------------------------------------------
// formatting
// ---------------------------------------------------------------------------

export function formatRgb({ r, g, b }: Rgb, alpha = 1): string {
  const base = `rgb(${Math.round(r)} ${Math.round(g)} ${Math.round(b)}`;
  return alpha >= 1 ? `${base})` : `${base} / ${round(alpha, 3)})`;
}

export function formatHsl({ h, s, l }: Hsl, alpha = 1): string {
  const base = `hsl(${round(h, 1)} ${round(s, 1)}% ${round(l, 1)}%`;
  return alpha >= 1 ? `${base})` : `${base} / ${round(alpha, 3)})`;
}

export function formatOklch({ l, c, h }: Oklch, alpha = 1): string {
  const base = `oklch(${round(l, 4)} ${round(c, 4)} ${round(h, 2)}`;
  return alpha >= 1 ? `${base})` : `${base} / ${round(alpha, 3)})`;
}

function round(value: number, places: number): number {
  const factor = 10 ** places;
  return Math.round(value * factor) / factor;
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max);
}

export const white: Rgb = { r: 255, g: 255, b: 255 };
export const black: Rgb = { r: 0, g: 0, b: 0 };
