import { Inter, JetBrains_Mono } from "next/font/google";

/**
 * Fonts are self-hosted by next/font at build time — the files are downloaded and
 * served from our own origin, so there is no request to fonts.googleapis.com at
 * runtime. That removes a third-party connection from the critical path (worth
 * ~100–300ms on a cold load) and avoids leaking visitor IPs to Google.
 */

export const inter = Inter({
  subsets: ["latin", "latin-ext"],
  variable: "--font-inter",

  /**
   * `swap` renders the fallback immediately and swaps when Inter loads, so text is
   * never invisible. The alternative, `optional`, would avoid the reflow but
   * silently drop the webfont on a slow connection — a site whose typography is
   * part of its argument should not become Arial for the visitors least likely to
   * come back.
   *
   * The `adjustFontFallback` default (on) scales the fallback metrics to match
   * Inter, which keeps the swap from shifting layout.
   */
  display: "swap",

  /**
   * Variable font, so every weight is one file. Listing discrete weights here
   * would download a separate file each.
   */
  axes: [],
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
   * Not preloaded. Mono is used by the terminal, code blocks and the playground —
   * none of which are above the fold on the landing page. Preloading it would
   * compete with Inter for the first-paint budget to render text nobody is looking
   * at yet.
   */
  preload: false,
  fallback: ["ui-monospace", "SFMono-Regular", "Menlo", "Consolas", "monospace"],
});

/** Both font variables, for the <html> className. */
export const fontVariables = `${inter.variable} ${jetbrainsMono.variable}`;
