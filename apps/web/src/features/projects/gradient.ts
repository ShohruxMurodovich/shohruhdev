/**
 * A deterministic gradient placeholder derived from a slug.
 *
 * Several of these systems are internal — a fuel-card billing CRM and an anonymous
 * employee-evaluation module have no public screenshot, and that is a fact about the
 * work rather than a gap to fill with a stock photo. A generated gradient gives each
 * project a stable visual identity so the grid reads as designed.
 *
 * Deterministic matters twice over. The same project gets the same gradient on every
 * render, so it does not flicker between navigations — and, more importantly, server
 * and client agree, which a Math.random() version would not: it would hydrate to a
 * different value and React would report a mismatch.
 *
 * Hues stay inside a band around the brand's 241.67 rather than spanning the wheel.
 * Random hues would produce a grid that looks like a colour test, not a portfolio.
 */

/** The brand hue. Every generated gradient orbits it. */
const brandHue = 241.67;

/** How far a hue may drift from the brand, in degrees. */
const hueSpread = 46;

/**
 * FNV-1a, 32-bit.
 *
 * Chosen over summing char codes because a plain sum collides on anagrams — and
 * `hujjat-uz` and `smart-office` are exactly the kind of similar-length slugs where a
 * weak hash yields visually identical gradients. FNV-1a is a few lines and spreads
 * short strings well.
 */
function hash(input: string): number {
  let value = 0x811c9dc5;
  for (let i = 0; i < input.length; i++) {
    value ^= input.charCodeAt(i);
    // The FNV prime, via shifts. Math.imul keeps the multiply in 32-bit space —
    // plain `*` would exceed Number's exact-integer range and lose low bits.
    value = Math.imul(value, 0x01000193);
  }
  // >>> 0 coerces to unsigned; the XOR above can leave it negative.
  return value >>> 0;
}

/**
 * A CSS gradient for a slug.
 *
 * Two radial gradients over a linear base, all in OKLCH so the interpolation stays
 * perceptually even. An sRGB gradient between two blues passes through a visibly
 * desaturated middle — the classic "muddy gradient" — because sRGB interpolation
 * cuts through the middle of the colour solid rather than around it.
 */
export function brandGradient(slug: string): string {
  const seed = hash(slug);

  // Two hues either side of the brand, so the gradient has direction rather than
  // being a single colour at two lightnesses.
  const drift = ((seed % (hueSpread * 2)) - hueSpread) * 0.6;
  const hueA = brandHue + drift;
  const hueB = brandHue + drift * -1.4;

  // Lightness varies within a narrow dark band. Anything lighter would fight the
  // white overlay text; anything darker would read as a broken image.
  const lightnessA = 0.3 + ((seed >>> 8) % 9) / 100;
  const lightnessB = 0.19 + ((seed >>> 16) % 7) / 100;

  // Highlight position, so the light source is not in the same corner every time.
  const originX = 14 + ((seed >>> 4) % 60);
  const originY = 10 + ((seed >>> 12) % 40);

  return [
    `radial-gradient(120% 120% at ${originX}% ${originY}%, oklch(${lightnessA + 0.09} 0.1 ${hueA}) 0%, transparent 58%)`,
    `radial-gradient(100% 100% at ${100 - originX}% ${100 - originY}%, oklch(${lightnessB} 0.07 ${hueB}) 0%, transparent 62%)`,
    `linear-gradient(140deg, oklch(${lightnessA} 0.085 ${hueA}) 0%, oklch(${lightnessB} 0.06 ${hueB}) 100%)`,
  ].join(", ");
}
