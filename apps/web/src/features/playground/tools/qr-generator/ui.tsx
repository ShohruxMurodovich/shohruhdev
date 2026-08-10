"use client";

import { useMemo, useState } from "react";
import {
  CodeArea,
  CopyButton,
  DownloadButton,
  ErrorNote,
  Note,
  Panel,
  Row,
  Select,
  SplitPane,
  Toggle,
} from "@/features/playground/shell";
import { Button } from "@/components/ui/button";
import {
  byteLength,
  capacityFor,
  encodeQr,
  errorLevels,
  qrExamples,
  renderSvg,
  type ErrorCorrection,
} from "./logic";

export function Tool() {
  const [text, setText] = useState(qrExamples[0].value);
  const [level, setLevel] = useState<ErrorCorrection>("M");
  const [transparent, setTransparent] = useState(false);

  const encoded = useMemo(() => encodeQr(text, level), [text, level]);

  /**
   * ALWAYS DARK MODULES ON LIGHT. Never the theme's colours.
   *
   * The first version of this used `currentColor` on `var(--background)`, so the
   * code followed the theme — which on this site's dark default produced a light
   * -on-dark, INVERTED code. It looks striking and it is out of spec: ISO/IEC
   * 18004 defines dark modules on a light background, and while most modern
   * phone cameras cope with an inverted code, "most" is doing a lot of work in a
   * sentence about something whose entire purpose is being pointed at by an
   * arbitrary scanner.
   *
   * The preview is the one people actually scan, so it is the one that most
   * needs to be correct. The same reasoning already applied to the download —
   * it was simply not carried across to the thing on screen.
   *
   * One rendering serves both. The white panel it sits in is deliberate contrast
   * against the page rather than an oversight.
   */
  const svg = useMemo(() => {
    if (!encoded.ok) return "";
    return renderSvg(encoded.matrix, encoded.size, {
      border: 4,
      foreground: "#000000",
      background: transparent ? "transparent" : "#ffffff",
    });
  }, [encoded, transparent]);

  const bytes = byteLength(text);
  const capacity = encoded.ok ? capacityFor(encoded.version, level) : undefined;

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap gap-2">
        {qrExamples.map((example) => (
          <Button
            key={example.label}
            variant="secondary"
            size="sm"
            onClick={() => setText(example.value)}
          >
            {example.label}
          </Button>
        ))}
      </div>

      <SplitPane>
        <div className="flex flex-col gap-4">
          <Panel title="Content">
            <CodeArea
              label="Text to encode"
              value={text}
              onChange={setText}
              rows={6}
              placeholder="https://example.com"
              invalid={!encoded.ok}
            />
            <p className="text-xs text-subtle-foreground">
              {bytes} bytes
              {capacity !== undefined && ` of ${capacity} at level ${level}`}
            </p>
          </Panel>

          <div className="flex flex-wrap items-end gap-3">
            <Select
              label="Error correction"
              value={level}
              onChange={setLevel}
              options={errorLevels.map((l) => ({ value: l.id, label: l.label }))}
              className="w-52"
            />
            <div className="pb-2">
              <Toggle
                label="Transparent background"
                checked={transparent}
                onChange={setTransparent}
              />
            </div>
          </div>

          {encoded.ok && (
            <dl className="rounded-lg border border-border bg-surface px-4 py-2">
              <Row
                label="Version"
                value={`${encoded.version} (${encoded.size}×${encoded.size} modules)`}
              />
              <Row
                label="Recovery"
                value={errorLevels.find((l) => l.id === level)?.recovers ?? ""}
                mono={false}
              />
            </dl>
          )}
        </div>

        <Panel
          title="QR code"
          actions={
            encoded.ok && (
              <>
                <CopyButton value={svg} label="Copy SVG" />
                <DownloadButton
                  value={svg}
                  filename="qr-code.svg"
                  mimeType="image/svg+xml"
                />
              </>
            )
          }
        >
          {encoded.ok ? (
            <div className="flex items-center justify-center rounded-xl border border-border bg-white p-6">
              {/*
                dangerouslySetInnerHTML on an SVG we generated ourselves from a
                boolean matrix. The only variable content is the path data, which
                is digits and letters produced by our own loop — the visitor's text
                never reaches the markup, it only decides which modules are dark.
              */}
              <div
                className="w-full max-w-[16rem]"
                dangerouslySetInnerHTML={{ __html: svg }}
              />
            </div>
          ) : (
            <ErrorNote>{encoded.error}</ErrorNote>
          )}
        </Panel>
      </SplitPane>

      <Note>
        Output is SVG, not a canvas bitmap, so it scales losslessly and prints sharp. It
        is drawn as a single <code className="font-mono text-xs">path</code> with merged
        horizontal runs rather than one rectangle per module — a version-10 code is 57×57,
        and three thousand elements is a document that is slow to paint and enormous to
        copy. The quiet zone is four modules because the spec requires four; scanners
        genuinely struggle with less. And the code stays dark-on-light whatever theme the
        page is in: ISO/IEC 18004 defines it that way, and an inverted code that most
        scanners cope with is not the same as one they all do.
      </Note>
    </div>
  );
}
