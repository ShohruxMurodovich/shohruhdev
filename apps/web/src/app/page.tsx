import type { Metadata } from "next";

/**
 * Phase 1 deliverable: a live reference for the token system.
 *
 * This is not the landing page — that arrives in Phase 2. It exists so the design
 * system is verifiable in a browser rather than only in a test: the three accent
 * roles side by side, every ramp step, both themes, at 375px and 1280px. The
 * measured contrast ratios are printed next to each swatch so the visual check and
 * the numbers can be compared in one glance.
 *
 * A Server Component with no interactivity, so it ships zero JavaScript.
 */

export const metadata: Metadata = {
  title: "Design system",
  description: "Token reference for shohruhdev.uz — accent roles, ramps, surfaces, type.",
  robots: { index: false, follow: false },
};

const brandRamp = [
  { step: "50", hex: "#eef7ff" },
  { step: "100", hex: "#d8edfe" },
  { step: "200", hex: "#b6dcfa" },
  { step: "300", hex: "#8dc7f3" },
  { step: "400", hex: "#69b1e6" },
  { step: "500", hex: "#50a4de", note: "--brand-fg" },
  { step: "600", hex: "#2585c0", note: "--ring" },
  { step: "700", hex: "#006295", note: "--brand · THE BRAND" },
  { step: "800", hex: "#004b74" },
  { step: "900", hex: "#003657" },
  { step: "950", hex: "#002037" },
];

const surfaces = [
  { name: "--background", cls: "bg-background", hex: "#030609" },
  { name: "--surface", cls: "bg-surface", hex: "#070c10" },
  { name: "--card", cls: "bg-card", hex: "#0f1318" },
  { name: "--popover", cls: "bg-popover", hex: "#12171b" },
  { name: "--inset", cls: "bg-inset", hex: "#02050a" },
];

const statuses = [
  { name: "success", text: "text-success", fill: "bg-success-fill" },
  { name: "warning", text: "text-warning", fill: "bg-warning-fill" },
  { name: "danger", text: "text-danger", fill: "bg-danger-fill" },
  { name: "info", text: "text-info", fill: "bg-info-fill" },
];

function Section({
  title,
  lead,
  children,
}: {
  title: string;
  lead?: string;
  children: React.ReactNode;
}) {
  return (
    <section className="border-t border-border py-14 first:border-t-0">
      <h2 className="text-2xl font-semibold tracking-tight">{title}</h2>
      {lead && (
        <p className="mt-2 max-w-2xl text-sm leading-relaxed text-muted-foreground">
          {lead}
        </p>
      )}
      <div className="mt-8">{children}</div>
    </section>
  );
}

export default function DesignSystemPage() {
  return (
    <main id="main" className="bg-aurora min-h-dvh">
      <div className="container-page py-16">
        <header className="max-w-3xl">
          <span className="badge-brand inline-flex items-center px-3 py-1 text-xs font-medium">
            Phase 1 · Foundation
          </span>
          <h1 className="text-gradient-brand mt-6 text-4xl font-semibold sm:text-5xl">
            Design system
          </h1>
          <p className="mt-5 text-lg leading-relaxed text-muted-foreground">
            Every ratio below was computed with culori and is asserted by{" "}
            <code className="rounded bg-inset px-1.5 py-0.5 text-sm text-brand-fg">
              tests/contrast.test.ts
            </code>
            . Changing a token that breaks a WCAG threshold fails CI.
          </p>
        </header>

        <Section
          title="The accent problem"
          lead="#006295 sits at 100% of the chroma sRGB can represent at its lightness and hue — it cannot be made more vivid on dark, only lighter. At 3.00:1 on the page background it scrapes the non-text floor and fails text legibility outright. So it is split into three roles."
        >
          <div className="grid gap-4 sm:grid-cols-3">
            <div className="card-surface overflow-hidden">
              <div className="flex h-28 items-center justify-center bg-brand">
                <span className="text-sm font-semibold text-brand-foreground">
                  white on brand
                </span>
              </div>
              <div className="p-4">
                <p className="font-mono text-xs text-brand-fg">--brand</p>
                <p className="mt-1 text-sm text-muted-foreground">
                  Fill only, always with white ink.
                </p>
                <p className="mt-3 font-mono text-xs tabular-nums text-success">
                  6.60:1 ✓ AA
                </p>
              </div>
            </div>

            <div className="card-surface overflow-hidden">
              <div className="flex h-28 items-center justify-center bg-background">
                <span className="text-lg font-semibold text-brand-fg">Accent text</span>
              </div>
              <div className="p-4">
                <p className="font-mono text-xs text-brand-fg">--brand-fg</p>
                <p className="mt-1 text-sm text-muted-foreground">
                  Links, icons, active nav, KPI numbers.
                </p>
                <p className="mt-3 font-mono text-xs tabular-nums text-success">
                  7.45:1 ✓ AAA on bg
                </p>
              </div>
            </div>

            <div className="card-surface overflow-hidden">
              <div className="flex h-28 items-center justify-center bg-background">
                <div className="rounded-lg border-2 border-ring px-4 py-2 text-sm">
                  focus ring
                </div>
              </div>
              <div className="p-4">
                <p className="font-mono text-xs text-brand-fg">--ring</p>
                <p className="mt-1 text-sm text-muted-foreground">
                  Focus rings, active borders, selection outlines.
                </p>
                <p className="mt-3 font-mono text-xs tabular-nums text-success">
                  4.90:1 ✓ needs 3.0
                </p>
              </div>
            </div>
          </div>

          <div className="mt-6 rounded-xl border border-border bg-inset p-4">
            <p className="text-sm">
              <span className="font-semibold text-danger">Never do this:</span>{" "}
              <span style={{ color: "#006295" }}>
                #006295 used as body text on the dark background
              </span>{" "}
              <span className="font-mono text-xs tabular-nums text-muted-foreground">
                — 3.00:1, fails AA
              </span>
            </p>
          </div>
        </Section>

        <Section
          title="Brand ramp"
          lead="Hue locked to 241.67 throughout. Chroma peaks mid-ramp because very light and very dark blues cannot hold high chroma in sRGB — 800 and above are clamped to the gamut boundary."
        >
          <div className="scroll-x -mx-1 px-1">
            <div className="flex min-w-max gap-2">
              {brandRamp.map((c) => (
                <div key={c.step} className="w-24 shrink-0">
                  <div
                    className="h-20 rounded-lg border border-border"
                    style={{ backgroundColor: c.hex }}
                  />
                  <p className="mt-2 font-mono text-2xs tabular-nums text-muted-foreground">
                    {c.step}
                  </p>
                  <p className="font-mono text-2xs tabular-nums text-subtle-foreground">
                    {c.hex}
                  </p>
                  {c.note && (
                    <p className="mt-1 text-2xs leading-tight text-brand-fg">{c.note}</p>
                  )}
                </div>
              ))}
            </div>
          </div>
        </Section>

        <Section
          title="Surfaces"
          lead="Five elevation levels. --foreground clears AA on every one of them, which the contrast test enforces per surface rather than only against the page background."
        >
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
            {surfaces.map((s) => (
              <div
                key={s.name}
                className={`${s.cls} rounded-xl border border-border p-4`}
              >
                <p className="font-mono text-xs text-foreground">{s.name}</p>
                <p className="mt-1 font-mono text-2xs tabular-nums text-subtle-foreground">
                  {s.hex}
                </p>
                <p className="mt-4 text-sm text-foreground">Foreground</p>
                <p className="text-sm text-muted-foreground">Muted</p>
                <p className="text-sm text-subtle-foreground">Subtle</p>
              </div>
            ))}
          </div>
        </Section>

        <Section
          title="Borders — the 1.4.11 distinction"
          lead="Two tokens, and the split is a WCAG requirement rather than a preference. A decorative divider is exempt from the 3:1 rule; the boundary of a control is not."
        >
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="card-surface p-5">
              <p className="font-mono text-xs text-brand-fg">--border · 1.33:1</p>
              <p className="mt-2 text-sm text-muted-foreground">
                Decorative only. Legal for a hairline separator, illegal on an input.
              </p>
              <hr className="mt-4 border-border" />
              <hr className="mt-2 border-border" />
            </div>
            <div className="card-surface p-5">
              <p className="font-mono text-xs text-brand-fg">--border-control · 3.30:1</p>
              <p className="mt-2 text-sm text-muted-foreground">
                Inputs, checkboxes, selects — anything with a boundary a user must
                perceive.
              </p>
              <label htmlFor="demo-input" className="sr-only-custom">
                Demonstration input
              </label>
              <input
                id="demo-input"
                type="text"
                placeholder="Placeholder is AA too (5.03:1)"
                className="mt-4 w-full rounded-lg border border-border-control bg-inset px-3 py-2 text-sm outline-none focus-visible:border-ring"
              />
            </div>
          </div>
        </Section>

        <Section
          title="Status — text and fill are different colours"
          lead="The most common status-colour bug: #ea6a64 is a good danger text colour at 6.36:1 on dark, and white on it is only 3.41:1. A solid destructive button must use the darker fill."
        >
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {statuses.map((s) => (
              <div key={s.name} className="card-surface overflow-hidden">
                <div className={`${s.fill} flex h-14 items-center justify-center`}>
                  <span className="text-sm font-semibold text-white">white on fill</span>
                </div>
                <div className="p-4">
                  <p className={`${s.text} text-sm font-semibold`}>{s.name} as text</p>
                  <p className="mt-1 font-mono text-2xs text-subtle-foreground">
                    --{s.name} / --{s.name}-fill
                  </p>
                </div>
              </div>
            ))}
          </div>
        </Section>

        <Section
          title="Typography"
          lead="Inter for UI, JetBrains Mono for code and the terminal. The scale is fluid via clamp() so headings scale smoothly instead of snapping at a breakpoint."
        >
          <div className="space-y-4">
            <p className="text-6xl font-semibold tracking-tighter">Display 6xl</p>
            <p className="text-4xl font-semibold tracking-tight">Heading 4xl</p>
            <p className="text-2xl font-semibold">Heading 2xl</p>
            <p className="container-content text-base leading-relaxed text-muted-foreground">
              Body copy at the content measure — capped at 44rem, roughly 72 characters.
              Beyond that the eye loses its place returning to the start of the next line,
              which is why the constraint is a token rather than a per-page decision.
            </p>
            <p className="font-mono text-sm text-brand-fg">
              const terminal = &quot;JetBrains Mono, ligatures off&quot;;
            </p>
            <p className="font-mono text-2xl tabular-nums">
              10,000+ · 50,000+ · 15+ · ~70%
            </p>
            <p className="text-sm text-subtle-foreground">
              Tabular figures above, so a counter animating to its final value does not
              jitter as glyph widths change.
            </p>
          </div>
        </Section>

        <Section
          title="Elevation"
          lead="Layered shadows tinted with the neutral hue rather than pure black — a pure-black shadow on a dark background reads as a grey smudge instead of depth."
        >
          <div className="grid gap-4 sm:grid-cols-3 lg:grid-cols-5">
            {["shadow-xs", "shadow-sm", "shadow-md", "shadow-lg", "shadow-xl"].map(
              (s) => (
                <div
                  key={s}
                  className={`${s} flex h-24 items-center justify-center rounded-xl border border-border bg-card`}
                >
                  <span className="font-mono text-xs text-muted-foreground">{s}</span>
                </div>
              ),
            )}
          </div>
          <div className="mt-4">
            <button
              type="button"
              className="shadow-brand dur-base ease-out-quart rounded-xl bg-brand px-5 py-2.5 text-sm font-medium text-brand-foreground transition-colors hover:bg-brand-hover"
            >
              Primary action · --shadow-brand
            </button>
          </div>
        </Section>

        <Section
          title="Glass"
          lead="--glass-bg is the card surface at 72% over the page background. Composited, --foreground stays at 17.4:1 and --brand-fg at 6.92:1 — the contrast test flattens the alpha before measuring, because a WCAG ratio between a translucent colour and anything else is meaningless."
        >
          <div className="bg-grid relative overflow-hidden rounded-2xl border border-border p-8">
            <div className="glass rounded-xl border p-6">
              <p className="font-semibold">Header surface</p>
              <p className="mt-1 text-sm text-muted-foreground">
                Legible over any scrolled content beneath it.
              </p>
              <p className="mt-3 text-sm text-brand-fg">Accent text through the blur</p>
            </div>
          </div>
        </Section>

        <footer className="border-t border-border py-10">
          <p className="text-sm text-subtle-foreground">
            Toggle your OS between light and dark to check both palettes. Narrow the
            window to 375px to check responsive behaviour.
          </p>
        </footer>
      </div>
    </main>
  );
}
