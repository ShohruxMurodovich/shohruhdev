"use client";

import { useMemo, useState } from "react";
import {
  CopyButton,
  ErrorNote,
  Field,
  Note,
  Panel,
  Row,
} from "@/features/playground/shell";
import Link from "next/link";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import {
  black,
  formatHsl,
  formatOklch,
  formatRgb,
  inSrgbGamut,
  judgeContrast,
  maxChroma,
  parseColor,
  rgbToHex,
  rgbToHsl,
  rgbToOklch,
  white,
  type ContrastVerdict,
} from "./logic";

const presets = [
  { label: "Brand", value: "#006295" },
  { label: "Brand text", value: "#4ea4dd" },
  { label: "Background", value: "#030609" },
  { label: "Card", value: "#0f1318" },
  { label: "Danger", value: "#ea6a64" },
];

export function Tool() {
  const [input, setInput] = useState("#006295");

  const parsed = useMemo(() => parseColor(input), [input]);

  const derived = useMemo(() => {
    if (!parsed.ok) return undefined;
    const { rgb, alpha } = parsed.value;
    const oklch = rgbToOklch(rgb);
    return {
      rgb,
      alpha,
      hsl: rgbToHsl(rgb),
      oklch,
      hex: rgbToHex(rgb, alpha),
      onWhite: judgeContrast(rgb, white),
      onBlack: judgeContrast(rgb, black),
      inGamut: inSrgbGamut(oklch),
      chromaLimit: maxChroma(oklch.l, oklch.h),
    };
  }, [parsed]);

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap gap-2">
        {presets.map((preset) => (
          <Button
            key={preset.value}
            variant="secondary"
            size="sm"
            onClick={() => setInput(preset.value)}
          >
            <span
              aria-hidden
              className="size-3 rounded-full border border-border"
              style={{ background: preset.value }}
            />
            {preset.label}
          </Button>
        ))}
      </div>

      <div className="flex flex-wrap items-end gap-3">
        <Field
          label="Colour"
          hint="hex, rgb(), hsl() or oklch()"
          value={input}
          onChange={setInput}
          placeholder="#006295"
          invalid={!parsed.ok}
          className="min-w-0 flex-1"
        />
        {/*
          A native colour picker alongside the text field. `type=color` only
          understands 6-digit hex, so it is fed the normalised value rather than
          the raw input — otherwise typing an oklch() would reset it to black.
        */}
        <input
          type="color"
          aria-label="Pick a colour"
          value={derived ? rgbToHex(derived.rgb) : "#000000"}
          onChange={(event) => setInput(event.target.value)}
          className="h-10 w-14 cursor-pointer rounded-lg border border-border-control bg-surface p-1 outline-none focus-visible:ring-2 focus-visible:ring-ring"
        />
      </div>

      {!parsed.ok && <ErrorNote>{parsed.error}</ErrorNote>}

      {derived && (
        <>
          <div
            className="flex h-24 items-end justify-end rounded-xl border border-border p-3"
            style={{ background: rgbToHex(derived.rgb, derived.alpha) }}
          >
            <span
              className="rounded bg-black/40 px-2 py-1 font-mono text-xs text-white backdrop-blur-sm"
              // The swatch's own colour is the label's background, so the label
              // needs a surface of its own or it becomes invisible on itself.
            >
              {derived.hex}
            </span>
          </div>

          <Panel title="Formats">
            <dl className="rounded-lg border border-border bg-surface px-4 py-2">
              {(
                [
                  ["Hex", derived.hex],
                  ["RGB", formatRgb(derived.rgb, derived.alpha)],
                  ["HSL", formatHsl(derived.hsl, derived.alpha)],
                  ["OKLCH", formatOklch(derived.oklch, derived.alpha)],
                ] as const
              ).map(([label, value]) => (
                <Row
                  key={label}
                  label={label}
                  value={
                    <span className="flex items-center gap-2">
                      <span className="min-w-0 break-all">{value}</span>
                      <CopyButton value={value} label="" />
                    </span>
                  }
                />
              ))}
            </dl>
          </Panel>

          <Panel title="Contrast">
            <div className="grid gap-3 sm:grid-cols-2">
              <ContrastCard
                label="On white"
                verdict={derived.onWhite}
                against="#ffffff"
                swatch={derived.hex}
              />
              <ContrastCard
                label="On black"
                verdict={derived.onBlack}
                against="#000000"
                swatch={derived.hex}
              />
            </div>
          </Panel>

          <Panel title="Gamut">
            <dl className="rounded-lg border border-border bg-surface px-4 py-2">
              <Row
                label="In sRGB"
                value={
                  derived.inGamut
                    ? "yes"
                    : "no — clipped to the nearest displayable colour"
                }
                mono={false}
                tone={derived.inGamut ? "success" : "warning"}
              />
              <Row
                label="Chroma"
                value={`${derived.oklch.c.toFixed(4)} of ${derived.chromaLimit.toFixed(4)} available`}
              />
              <Row
                label="Saturation used"
                value={`${((derived.oklch.c / Math.max(derived.chromaLimit, 1e-6)) * 100).toFixed(1)}% of what sRGB can show at this lightness and hue`}
                mono={false}
                tone={
                  derived.oklch.c / Math.max(derived.chromaLimit, 1e-6) > 0.98
                    ? "warning"
                    : "default"
                }
              />
            </dl>
          </Panel>

          <Note>
            The last row is the one worth looking at. A colour near 100% has no headroom —
            you cannot make it more vivid, only lighter, which changes the colour. That is
            exactly the finding that gave this site three accent tokens instead of one,
            and it is written up in{" "}
            <Link
              href="/blog/the-accent-colour-was-on-the-gamut-wall"
              className="text-brand-fg underline underline-offset-2"
            >
              the post about it
            </Link>
            .
          </Note>
        </>
      )}
    </div>
  );
}

function ContrastCard({
  label,
  verdict,
  against,
  swatch,
}: {
  label: string;
  verdict: ContrastVerdict;
  against: string;
  swatch: string;
}) {
  return (
    <div className="flex flex-col gap-2 rounded-lg border border-border bg-surface p-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-medium text-muted-foreground">{label}</span>
        <span className="font-mono text-lg font-semibold tabular-nums text-foreground">
          {verdict.ratio.toFixed(2)}:1
        </span>
      </div>

      <div
        className="grid h-12 place-items-center rounded"
        style={{ background: against }}
      >
        <span className="text-sm font-medium" style={{ color: swatch }}>
          Sample text
        </span>
      </div>

      <ul className="flex flex-wrap gap-1.5">
        <Badge ok={verdict.aa} text="AA 4.5" />
        <Badge ok={verdict.aaLarge} text="AA large 3.0" />
        <Badge ok={verdict.aaa} text="AAA 7.0" />
        <Badge ok={verdict.nonText} text="Non-text 3.0" />
      </ul>
    </div>
  );
}

/**
 * A pass/fail chip.
 *
 * The ✓/✗ is not decorative — it is what carries the state for anyone who cannot
 * distinguish the two colours, which WCAG 1.4.1 requires. The `sr-only` text spells
 * it out rather than leaving a screen reader to read a symbol.
 */
function Badge({ ok, text }: { ok: boolean; text: string }) {
  return (
    <li
      className={cn(
        "inline-flex items-center gap-1 rounded border px-1.5 py-0.5 text-2xs font-medium",
        ok
          ? "border-success-text/40 text-success-text"
          : "border-danger-text/40 text-danger-text",
      )}
    >
      <span aria-hidden>{ok ? "✓" : "✗"}</span>
      <span className="sr-only">{ok ? "passes" : "fails"}</span>
      {text}
    </li>
  );
}
