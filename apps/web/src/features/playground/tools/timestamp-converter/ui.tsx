"use client";

import { useEffect, useMemo, useState } from "react";
import { Clock } from "lucide-react";
import {
  CopyButton,
  ErrorNote,
  Field,
  Note,
  Panel,
  Row,
  Select,
} from "@/features/playground/shell";
import { Button } from "@/components/ui/button";
import {
  parseTimestamp,
  render,
  timestampExamples,
  toTimestamp,
  type Unit,
} from "./logic";

export function Tool() {
  const [input, setInput] = useState("");
  const [unit, setUnit] = useState<Unit | "auto">("auto");

  /**
   * `now` lives in state and ticks, rather than being read during render.
   *
   * Reading the clock while rendering makes the component impure. A LAZY
   * INITIALISER reads it once, at mount, which is a single impure call rather
   * than one per render — and there is no hydration mismatch to worry about
   * because this component is loaded with `ssr: false` and never renders on a
   * server.
   *
   * The effect then only SUBSCRIBES. That is what effects are for, and it is why
   * this passes React's `set-state-in-effect` rule while the obvious version —
   * `setNow(new Date())` in the effect body — does not.
   */
  const [now, setNow] = useState(() => new Date());

  useEffect(() => {
    const timer = setInterval(() => setNow(new Date()), 1000);
    return () => clearInterval(timer);
  }, []);

  const parsed = useMemo(
    () => (input.trim() === "" ? undefined : parseTimestamp(input, unit)),
    [input, unit],
  );

  const rendered = useMemo(() => {
    if (!parsed?.ok) return undefined;
    return render(parsed.value.date, now);
  }, [parsed, now]);

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap gap-2">
        <Button
          variant="primary"
          size="sm"
          onClick={() => {
            setUnit("auto");
            setInput(String(Math.floor(Date.now() / 1000)));
          }}
        >
          <Clock aria-hidden />
          Now
        </Button>
        {timestampExamples.map((example) => (
          <Button
            key={example.label}
            variant="secondary"
            size="sm"
            onClick={() => {
              setUnit("auto");
              setInput(example.value);
            }}
          >
            {example.label}
          </Button>
        ))}
      </div>

      <div className="flex flex-wrap items-end gap-3">
        <Field
          label="Timestamp or date"
          hint="a number, or anything Date understands"
          value={input}
          onChange={setInput}
          placeholder="1754784000  ·  2026-08-10T00:00:00Z"
          invalid={parsed?.ok === false}
          className="min-w-0 flex-1"
        />
        <Select
          label="Unit"
          value={unit}
          onChange={setUnit}
          options={[
            { value: "auto", label: "Detect from magnitude" },
            { value: "seconds", label: "Seconds" },
            { value: "milliseconds", label: "Milliseconds" },
            { value: "microseconds", label: "Microseconds" },
            { value: "nanoseconds", label: "Nanoseconds" },
          ]}
          className="w-56"
        />
      </div>

      {parsed?.ok === false && <ErrorNote>{parsed.error}</ErrorNote>}

      {parsed?.ok && rendered && (
        <>
          {parsed.value.inferred && /^-?\d+$/.test(input.trim()) && (
            <p className="rounded-lg border border-border bg-surface px-3 py-2 text-sm text-muted-foreground">
              Read as <strong className="text-foreground">{parsed.value.unit}</strong>{" "}
              from its magnitude. Change the unit above to override.
            </p>
          )}

          <Panel
            title="As a date"
            actions={<CopyButton value={rendered.iso} label="Copy ISO" />}
          >
            <dl className="rounded-lg border border-border bg-surface px-4 py-2">
              <Row label="ISO 8601" value={rendered.iso} />
              <Row label="UTC" value={rendered.utc} mono={false} />
              <Row
                label={`Local (${rendered.localZone})`}
                value={rendered.local}
                mono={false}
              />
              <Row label="Relative" value={rendered.relative} mono={false} />
              <Row label="Day" value={rendered.dayOfWeek} mono={false} />
              <Row label="ISO week" value={rendered.isoWeek} />
              <Row label="Day of year" value={String(rendered.dayOfYear)} />
            </dl>
          </Panel>

          <Panel title="As a timestamp">
            <dl className="rounded-lg border border-border bg-surface px-4 py-2">
              {(["seconds", "milliseconds", "microseconds", "nanoseconds"] as Unit[]).map(
                (each) => (
                  <Row
                    key={each}
                    label={each}
                    value={
                      <span className="flex items-center gap-2">
                        <span>{toTimestamp(parsed.value.date, each)}</span>
                        <CopyButton
                          value={toTimestamp(parsed.value.date, each)}
                          label=""
                        />
                      </span>
                    }
                  />
                ),
              )}
            </dl>
            {rendered.hasSubSecond && (
              <p className="text-xs text-warning-text">
                This instant is not on a second boundary — converting to seconds loses the
                fraction.
              </p>
            )}
          </Panel>
        </>
      )}

      <Note>
        <code className="font-mono text-xs">1754784000</code> and{" "}
        <code className="font-mono text-xs">1754784000000</code> are both plausible inputs
        and differ by a factor of a thousand. The unit is inferred from digit count,
        because the alternative reading is never close: a 13-digit value read as seconds
        lands in the year 55000. What the tool assumed is stated above the result rather
        than hidden.
      </Note>
    </div>
  );
}
