"use client";

import { useCallback, useState } from "react";
import { RefreshCw } from "lucide-react";
import {
  Actions,
  CodeArea,
  CopyButton,
  ErrorNote,
  Field,
  NumberField,
  Note,
  Panel,
  Row,
  Select,
} from "@/features/playground/shell";
import { Button } from "@/components/ui/button";
import { generate, inspect, type UuidVersion } from "./logic";

export function Tool() {
  const [version, setVersion] = useState<UuidVersion>("v7");
  const [count, setCount] = useState(5);
  const [toInspect, setToInspect] = useState("");

  /**
   * Generated with a LAZY INITIALISER, then adjusted during render when the
   * options change — not in an effect.
   *
   * The effect version is what everyone writes first, and React's
   * `set-state-in-effect` rule rejects it: calling setState synchronously in an
   * effect body renders the component, commits an empty list, then immediately
   * renders again. The visitor sees one frame of nothing, and the component
   * renders twice on every option change.
   *
   * The pattern below is React's own answer to "derive state from a changing
   * input": keep the last inputs alongside the value, compare during render, and
   * setState right there. React discards the in-progress render and restarts with
   * the new state before touching the DOM — so there is no wasted commit and no
   * empty frame.
   *
   * Calling `generate` during render is impure, which normally rules this out.
   * It is safe here for a specific reason: the component is loaded with
   * `ssr: false`, so it never renders on a server, and a StrictMode double-render
   * merely draws a second set of random values and keeps one. Two random UUIDs
   * are equally correct.
   */
  const [values, setValues] = useState<string[]>(() => generate("v7", 5));
  const [lastOptions, setLastOptions] = useState({ version, count });

  if (lastOptions.version !== version || lastOptions.count !== count) {
    setLastOptions({ version, count });
    setValues(generate(version, count));
  }

  const regenerate = useCallback(() => {
    setValues(generate(version, count));
  }, [version, count]);

  const inspection = toInspect.trim() === "" ? undefined : inspect(toInspect);

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-col gap-4">
        <Actions>
          <Select
            label="Version"
            value={version}
            onChange={setVersion}
            options={[
              { value: "v7", label: "v7 — time-ordered" },
              { value: "v4", label: "v4 — random" },
            ]}
            className="w-56"
          />
          <NumberField
            label="How many"
            value={count}
            onChange={setCount}
            min={1}
            max={100}
            className="w-28"
          />
          <div className="ml-auto flex gap-2 pb-1">
            <Button variant="secondary" size="sm" onClick={regenerate}>
              <RefreshCw aria-hidden />
              Regenerate
            </Button>
          </div>
        </Actions>

        <Panel
          title="Generated"
          actions={<CopyButton value={values.join("\n")} label="Copy all" />}
        >
          <CodeArea
            label="Generated UUIDs"
            value={values.join("\n")}
            rows={Math.min(Math.max(values.length, 3), 12)}
            readOnly
          />
        </Panel>

        <Note>
          {version === "v7" ? (
            <>
              v7 puts 48 bits of Unix milliseconds at the front, so values sort by
              creation time. That is why this project uses them for primary keys: B-tree
              inserts land at the right edge of the index instead of scattering across it
              and dirtying pages everywhere — which is exactly what v4 does.
            </>
          ) : (
            <>
              v4 is 122 random bits. Fine as an identifier, poor as a database key:
              because the values are unordered, every insert lands in a different page of
              the index. v7 solves that without giving up uniqueness.
            </>
          )}
        </Note>
      </div>

      <div className="flex flex-col gap-4">
        <Field
          label="Inspect a UUID"
          hint="paste one to read back what it encodes"
          value={toInspect}
          onChange={setToInspect}
          placeholder={values[0] ?? "019fec54-b48f-74c6-a139-3e4adbf60f49"}
          invalid={inspection?.ok === false}
        />

        {inspection?.ok === false && <ErrorNote>{inspection.error}</ErrorNote>}

        {inspection?.ok && (
          <dl className="rounded-lg border border-border bg-surface px-4 py-2">
            <Row label="Canonical" value={inspection.value.canonical} />
            <Row label="Version" value={inspection.value.versionName} mono={false} />
            <Row label="Variant" value={inspection.value.variant} mono={false} />
            {inspection.value.timestamp && (
              <Row
                label="Encoded time"
                value={
                  <>
                    {inspection.value.timestamp.toISOString()}
                    <span className="ml-2 text-subtle-foreground">
                      ({inspection.value.timestamp.getTime()} ms)
                    </span>
                  </>
                }
              />
            )}
            <Row label="Hex" value={inspection.value.hex} />
            <Row label="URN" value={inspection.value.urn} />
            {inspection.value.special && (
              <Row
                label="Note"
                value={inspection.value.special}
                mono={false}
                tone="warning"
              />
            )}
          </dl>
        )}
      </div>
    </div>
  );
}
