"use client";

import { useMemo, useState } from "react";
import { ArrowLeftRight } from "lucide-react";
import {
  Actions,
  CodeArea,
  CopyButton,
  ErrorNote,
  Note,
  Panel,
  Select,
  SplitPane,
} from "@/features/playground/shell";
import { Button } from "@/components/ui/button";
import {
  base64ToBytes,
  decodeBase64,
  encodeBase64,
  encodedOverhead,
  formatBytes,
  sniffContent,
  type Variant,
} from "./logic";

type Direction = "encode" | "decode";

const sample = "Nothing you type here leaves your browser — привет 👋";

export function Tool() {
  const [direction, setDirection] = useState<Direction>("encode");
  const [variant, setVariant] = useState<Variant>("standard");
  const [input, setInput] = useState(sample);

  const output = useMemo(() => {
    if (input === "") return { ok: true as const, value: "" };
    return direction === "encode"
      ? { ok: true as const, value: encodeBase64(input, variant) }
      : decodeBase64(input);
  }, [input, direction, variant]);

  /** What the decoded bytes look like, when they are not text. */
  const sniffed = useMemo(() => {
    if (direction !== "decode" || input.trim() === "") return undefined;
    const bytes = base64ToBytes(input.trim().replace(/\s+/g, ""));
    if (!bytes.ok) return undefined;
    return { kind: sniffContent(bytes.value), size: bytes.value.length };
  }, [direction, input]);

  const swap = () => {
    // Carries the output across, which is what makes a round trip one click
    // instead of a copy and a paste.
    if (output.ok) setInput(output.value);
    setDirection(direction === "encode" ? "decode" : "encode");
  };

  const inputBytes = useMemo(() => new TextEncoder().encode(input).length, [input]);

  return (
    <div className="flex flex-col gap-6">
      <Actions>
        <Select
          label="Direction"
          value={direction}
          onChange={setDirection}
          options={[
            { value: "encode", label: "Text → Base64" },
            { value: "decode", label: "Base64 → Text" },
          ]}
          className="w-48"
        />
        {direction === "encode" && (
          <Select
            label="Variant"
            value={variant}
            onChange={setVariant}
            options={[
              { value: "standard", label: "Standard (+/ with padding)" },
              { value: "url", label: "URL-safe (-_ no padding)" },
            ]}
            className="w-64"
          />
        )}
        <div className="ml-auto flex gap-2 pb-1">
          <Button variant="secondary" size="sm" onClick={swap}>
            <ArrowLeftRight aria-hidden />
            Swap
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setInput("")}>
            Clear
          </Button>
        </div>
      </Actions>

      <SplitPane>
        <Panel title={direction === "encode" ? "Plain text" : "Base64"}>
          <CodeArea
            label={direction === "encode" ? "Text to encode" : "Base64 to decode"}
            value={input}
            onChange={setInput}
            placeholder={direction === "encode" ? "Type anything" : "eyJhbGciOi…"}
            invalid={!output.ok}
          />
          <p className="text-xs text-subtle-foreground">
            {formatBytes(inputBytes)}
            {sniffed && ` · decodes to ${formatBytes(sniffed.size)}`}
          </p>
        </Panel>

        <Panel
          title={direction === "encode" ? "Base64" : "Plain text"}
          actions={
            output.ok && output.value !== "" && <CopyButton value={output.value} />
          }
        >
          {output.ok ? (
            <>
              <CodeArea label="Result" value={output.value} readOnly />
              {direction === "encode" && output.value !== "" && (
                <p className="text-xs text-subtle-foreground">
                  {formatBytes(output.value.length)} ·{" "}
                  {encodedOverhead(inputBytes, output.value.length)} over the raw bytes
                </p>
              )}
            </>
          ) : (
            <div className="flex flex-col gap-3">
              <ErrorNote>{output.error}</ErrorNote>
              {sniffed?.kind && (
                <Note>
                  The bytes decode cleanly and look like <strong>{sniffed.kind}</strong>.
                  This tool shows text; binary needs a different destination.
                </Note>
              )}
            </div>
          )}
        </Panel>
      </SplitPane>

      <Note>
        Encoding goes through <code className="font-mono text-xs">TextEncoder</code>, not{" "}
        <code className="font-mono text-xs">btoa</code>. btoa throws on any character
        above U+00FF, which is why the widely-copied workaround wraps it in two functions
        deprecated since ES3 — and why so many Base64 tools quietly mangle emoji and
        non-Latin scripts.
      </Note>
    </div>
  );
}
