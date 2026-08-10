import { ImageResponse } from "next/og";

/**
 * The default Open Graph image.
 *
 * Generated at build time by Satori rather than being a static PNG, so it stays in step
 * with the design tokens instead of being a file somebody has to remember to re-export.
 *
 * THREE SATORI CONSTRAINTS THIS FILE RESPECTS
 *
 * 1. NO CSS custom properties. `var(--brand)` resolves to nothing here — Satori has no
 *    cascade and no stylesheet — so every colour is a literal hex, each one annotated
 *    with the token it mirrors. If theme.css changes, these change with it by hand.
 * 2. NO CSS Grid. `display: grid` is unsupported. Everything is flexbox, and every
 *    container states `display: flex` explicitly because Satori does not default to it
 *    the way a browser does for many elements.
 * 3. NO Tailwind classes. There is no stylesheet to resolve them against; `className`
 *    is silently ignored. All styling is inline.
 *
 * A fourth, subtler one: `alt` is set on the OG metadata rather than here, because this
 * output IS an image and has nothing to describe itself to.
 */

export const alt = "Shohrux Abdullaev — Full-Stack Engineer";

/** 1200×630 is the ratio every major platform crops to. */
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

/**
 * Colours, mirroring styles/theme.css. Hardcoded because of constraint 1 above.
 *
 *   background  --background   #030609
 *   card        --card         #0f1318
 *   foreground  --foreground   #f1f4f6
 *   muted       --muted-fg     #9fa5ac
 *   brand       --brand        #006295  (fill only — white ink on top)
 *   brandFg     --brand-fg     #50a4de  (accent text, 7.45:1 on background)
 *   border      --border       #23282d
 */
const colors = {
  background: "#030609",
  card: "#0f1318",
  foreground: "#f1f4f6",
  muted: "#9fa5ac",
  brand: "#006295",
  brandFg: "#50a4de",
  border: "#23282d",
};

export default function Image() {
  return new ImageResponse(
    <div
      style={{
        width: "100%",
        height: "100%",
        display: "flex",
        flexDirection: "column",
        justifyContent: "space-between",
        background: colors.background,
        // A radial highlight, echoing the site's aurora background. Satori supports
        // gradients even though it does not support filters.
        backgroundImage: `radial-gradient(1000px 600px at 12% 8%, ${colors.brand}33 0%, transparent 60%)`,
        padding: 72,
        // System font stack: no font file is loaded, so Satori falls back to what the
        // build environment provides. Fetching Inter here would add a network
        // dependency to every OG render for a difference nobody will notice at
        // thumbnail size in a social feed.
        fontFamily: "sans-serif",
      }}
    >
      <div style={{ display: "flex", alignItems: "center", gap: 16 }}>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            width: 56,
            height: 56,
            borderRadius: 12,
            background: colors.brand,
            color: "#ffffff",
            fontSize: 24,
            fontWeight: 700,
          }}
        >
          sa
        </div>
        <div style={{ display: "flex", fontSize: 26, color: colors.muted }}>
          <span style={{ color: colors.foreground }}>shohruhdev</span>
          <span>.uz</span>
        </div>
      </div>

      <div style={{ display: "flex", flexDirection: "column", gap: 24 }}>
        <div
          style={{
            display: "flex",
            fontSize: 68,
            fontWeight: 700,
            color: colors.foreground,
            lineHeight: 1.1,
            letterSpacing: -1.5,
          }}
        >
          Shohrux Abdullaev
        </div>
        <div
          style={{
            display: "flex",
            fontSize: 32,
            color: colors.brandFg,
          }}
        >
          Full-Stack Engineer · FinTech, EdTech & Enterprise
        </div>
      </div>

      <div
        style={{
          display: "flex",
          gap: 12,
          paddingTop: 28,
          borderTop: `1px solid ${colors.border}`,
        }}
      >
        {["React", "TypeScript", "Python", "Go", "PostgreSQL", "LLM tooling"].map(
          (tag) => (
            <div
              key={tag}
              style={{
                display: "flex",
                padding: "8px 16px",
                borderRadius: 8,
                background: colors.card,
                border: `1px solid ${colors.border}`,
                color: colors.muted,
                fontSize: 20,
              }}
            >
              {tag}
            </div>
          ),
        )}
      </div>
    </div>,
    size,
  );
}
