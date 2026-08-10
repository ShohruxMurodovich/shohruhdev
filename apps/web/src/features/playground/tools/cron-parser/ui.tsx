"use client";

import { useMemo, useState } from "react";
import { AlertTriangle } from "lucide-react";
import {
  ErrorNote,
  Field,
  Note,
  Panel,
  Row,
  SplitPane,
} from "@/features/playground/shell";
import { Button } from "@/components/ui/button";
import { cronExamples, describeCron, hasDayUnion, nextRuns, parseCron } from "./logic";

const fieldNames = ["minute", "hour", "day of month", "month", "day of week"];

export function Tool() {
  const [expression, setExpression] = useState("*/15 * * * *");

  const parsed = useMemo(() => parseCron(expression), [expression]);

  /**
   * `now` is captured once per parse rather than read during render.
   *
   * A component that reads the clock while rendering is impure, and under React's
   * double-render it would compute two different "next run" lists for one paint.
   */
  const runs = useMemo(() => {
    if (!parsed.ok) return [];
    return nextRuns(parsed.value, new Date(), 8);
  }, [parsed]);

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap gap-2">
        {cronExamples.map((example) => (
          <Button
            key={example.expression}
            variant="secondary"
            size="sm"
            onClick={() => setExpression(example.expression)}
          >
            {example.label}
          </Button>
        ))}
      </div>

      <Field
        label="Expression"
        hint="minute hour day-of-month month day-of-week"
        value={expression}
        onChange={setExpression}
        placeholder="*/15 * * * *"
        invalid={!parsed.ok}
      />

      {/* The five fields, labelled — half of reading cron is remembering the order. */}
      <div className="grid grid-cols-5 gap-2">
        {expression
          .trim()
          .split(/\s+/)
          .slice(0, 5)
          .map((part, index) => (
            <div
              key={index}
              className={
                parsed.ok === false && parsed.fieldIndex === index
                  ? "rounded-lg border border-danger-text bg-danger-text/5 px-2 py-1.5 text-center"
                  : "rounded-lg border border-border bg-surface px-2 py-1.5 text-center"
              }
            >
              <p className="truncate font-mono text-sm text-foreground">{part}</p>
              <p className="mt-0.5 text-2xs leading-tight text-subtle-foreground">
                {fieldNames[index]}
              </p>
            </div>
          ))}
      </div>

      {!parsed.ok && <ErrorNote>{parsed.error}</ErrorNote>}

      {parsed.ok && (
        <>
          <p className="rounded-lg border border-brand-border bg-brand-subtle px-4 py-3 text-base leading-relaxed text-foreground">
            {describeCron(parsed.value)}
          </p>

          {hasDayUnion(parsed.value) && (
            <p className="flex items-start gap-2 rounded-lg border border-warning-text/40 bg-warning-text/5 px-3 py-2 text-sm text-foreground">
              <AlertTriangle
                className="mt-0.5 size-4 shrink-0 text-warning-text"
                aria-hidden
              />
              <span>
                <strong>Both day fields are restricted.</strong> Cron treats day-of-month
                and day-of-week as OR, not AND — this fires on days matching{" "}
                <em>either</em>. It reads like a bug and it is in the crontab(5) man page.
              </span>
            </p>
          )}

          <SplitPane>
            <Panel title="Next runs (UTC)">
              <ol className="rounded-lg border border-border bg-surface px-4 py-2">
                {runs.length === 0 ? (
                  <li className="py-3 text-sm text-muted-foreground">
                    This schedule never fires — the day and month combination cannot occur
                    (30 February, for instance).
                  </li>
                ) : (
                  runs.map((run) => (
                    <li
                      key={run.toISOString()}
                      className="flex flex-wrap items-baseline justify-between gap-2 border-b border-border py-1.5 text-sm last:border-b-0"
                    >
                      <span className="font-mono text-foreground">
                        {run.toISOString().replace(".000Z", "Z")}
                      </span>
                      <span className="text-xs text-subtle-foreground">
                        {new Intl.DateTimeFormat("en-GB", {
                          weekday: "short",
                          day: "numeric",
                          month: "short",
                          timeZone: "UTC",
                        }).format(run)}
                      </span>
                    </li>
                  ))
                )}
              </ol>
            </Panel>

            <Panel title="Fields">
              <dl className="rounded-lg border border-border bg-surface px-4 py-2">
                {(
                  [
                    ["Minute", parsed.value.minute],
                    ["Hour", parsed.value.hour],
                    ["Day of month", parsed.value.dayOfMonth],
                    ["Month", parsed.value.month],
                    ["Day of week", parsed.value.dayOfWeek],
                  ] as const
                ).map(([label, field]) => (
                  <Row
                    key={label}
                    label={label}
                    value={
                      field.wildcard
                        ? "every"
                        : field.values.length > 12
                          ? `${field.values.length} values`
                          : field.values.join(", ")
                    }
                  />
                ))}
                {parsed.value.shorthand && (
                  <Row
                    label="Shorthand"
                    value={`${parsed.value.shorthand} → ${parsed.value.normalised}`}
                  />
                )}
              </dl>
            </Panel>
          </SplitPane>

          <Note>
            Times are computed in UTC. Cron itself runs in the machine&rsquo;s local zone
            — which means a schedule near a DST boundary can skip or repeat, and no single
            answer to &ldquo;what does 02:30 mean on the night the clocks move&rdquo; is
            right for everyone. Showing UTC is the unambiguous option.
          </Note>
        </>
      )}
    </div>
  );
}
