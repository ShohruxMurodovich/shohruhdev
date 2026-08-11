import { Geist, JetBrains_Mono } from "next/font/google";

/**
 * Fonts are self-hosted by next/font at build time — the files are downloaded and
 * served from our own origin, so there is no request to fonts.googleapis.com at
 * runtime. That removes a third-party connection from the critical path (worth
 * ~100–300ms on a cold load) and avoids leaking visitor IPs to Google.
 */

/**
 * Geist, not Inter.
 *
 * Inter is the reflexive choice for a developer site, which is exactly the
 * problem: on a page whose argument is "this person has judgement", the typeface
 * everyone defaults to is the one that says nothing. Geist is drawn for product
 * and interface surfaces, holds a tighter fit at display sizes — which the
 * rebuilt type scale leans on — and reads as chosen rather than inherited.
 *
 * Note there is no `axes` option here. Inter exposes an optical-size axis and so
 * accepts one; Geist does not declare extra axes, and passing `axes: []` to it is
 * a type error rather than a no-op. Checked against the generated font types
 * rather than assumed.
 */
export const geist = Geist({
  subsets: ["latin", "latin-ext"],
  variable: "--font-geist",

  /**
   * `swap` renders the fallback immediately and swaps when Geist loads, so text is
   * never invisible. The alternative, `optional`, would avoid the reflow but
   * silently drop the webfont on a slow connection — a site whose typography is
   * part of its argument should not become Arial for the visitors least likely to
   * come back.
   *
   * The `adjustFontFallback` default (on) scales the fallback metrics to match
   * Geist, which keeps the swap from shifting layout — this is what holds CLS
   * down through the swap.
   */
  display: "swap",
  preload: true,
  fallback: [
    "ui-sans-serif",
    "system-ui",
    "-apple-system",
    "Segoe UI",
    "Helvetica Neue",
    "Arial",
    "sans-serif",
  ],
});

export const jetbrainsMono = JetBrains_Mono({
  subsets: ["latin"],
  variable: "--font-jetbrains-mono",
  display: "swap",

  /**
   * Kept through the redesign on purpose. The terminal's `neofetch` prints ASCII
   * art beside a fixed column of facts, and a 76-character line wrapping once
   * already broke that alignment in Phase 5. Swapping the mono face re-opens that
   * risk for a change nobody would consciously notice.
   *
   * Not preloaded. Mono is used by the terminal, code blocks and the playground —
   * none of which are above the fold on the landing page. Preloading it would
   * compete with Geist for the first-paint budget to render text nobody is
   * looking at yet.
   */
  preload: false,
  fallback: ["ui-monospace", "SFMono-Regular", "Menlo", "Consolas", "monospace"],
});

/** Both font variables, for the <html> className. */
export const fontVariables = `${geist.variable} ${jetbrainsMono.variable}`;
