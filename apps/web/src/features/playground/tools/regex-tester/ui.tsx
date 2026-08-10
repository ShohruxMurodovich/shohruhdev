"use client";

import { useEffect, useMemo, useState } from "react";
import { AlertTriangle, ShieldAlert, Timer } from "lucide-react";
import {
  Actions,
  CodeArea,
  ErrorNote,
  Field,
  Note,
  Panel,
  SplitPane,
  Toggle,
} from "@/features/playground/shell";
import { Button } from "@/components/ui/button";
import { looksCatastrophic, regexExamples } from "./logic";
import { useRegexWorker } from "./use-regex-worker";

const allFlags = [
  { flag: "g", label: "global" },
  { flag: "i", label: "ignore case" },
  { flag: "m", label: "multiline ^$" },
  { flag: "s", label: "dotall" },
  { flag: "u", label: "unicode" },
] as const;

const matchLimit = 500;

export function Tool() {
  const [pattern, setPattern] = useState(regexExamples[0].pattern);
  const [flags, setFlags] = useState(regexExamples[0].flags);
  const [input, setInput] = useState(regexExamples[0].input);

  const { state, run, budgetMs } = useRegexWorker();

  /**
   * Debounced, because a Worker is spawned per run.
   *
   * 200 ms is below the threshold where typing feels laggy and well above the
   * inter-keystroke interval, so a burst of typing produces one run rather than
   * twelve — each of which would otherwise start and immediately terminate a
   * thread.
   */
  useEffect(() => {
    const timer = setTimeout(() => {
      if (pattern === "") return;
      run({ pattern, flags, input, limit: matchLimit });
    }, 200);
    return () => clearTimeout(timer);
  }, [pattern, flags, input, run]);

  const risky = useMemo(() => looksCatastrophic(pattern), [pattern]);

  const toggleFlag = (flag: string) => {
    setFlags((current) =>
      current.includes(flag)
        ? current.replace(flag, "")
        : // Kept in a stable order, so `gi` and `ig` do not both appear depending
          // on click order.
          allFlags
            .map((f) => f.flag)
            .filter((f) => current.includes(f) || f === flag)
            .join(""),
    );
  };

  const response = state.status === "done" ? state.response : undefined;

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap gap-2">
        {regexExamples.map((example) => (
          <Button
            key={example.label}
            variant="secondary"
            size="sm"
            onClick={() => {
              setPattern(example.pattern);
              setFlags(example.flags);
              setInput(example.input);
            }}
          >
            {example.label}
          </Button>
        ))}
      </div>

      <Actions>
        <Field
          label="Pattern"
          value={pattern}
          onChange={setPattern}
          placeholder="\\d{4}-\\d{2}-\\d{2}"
          className="min-w-0 flex-1"
          invalid={response?.status === "invalid"}
        />
        <div className="flex flex-wrap gap-x-4 gap-y-1 pb-2">
          {allFlags.map(({ flag, label }) => (
            <Toggle
              key={flag}
              label={`${flag} — ${label}`}
              checked={flags.includes(flag)}
              onChange={() => toggleFlag(flag)}
            />
          ))}
        </div>
      </Actions>

      {risky && (
        <p className="flex items-start gap-2 rounded-lg border border-warning-text/40 bg-warning-text/5 px-3 py-2 text-sm text-foreground">
          <ShieldAlert className="mt-0.5 size-4 shrink-0 text-warning-text" aria-hidden />
          <span>
            This pattern has a nested quantifier — the shape that backtracks
            exponentially. Run it anyway: that is what the Worker is for.
          </span>
        </p>
      )}

      <SplitPane>
        <Panel title="Test against">
          <CodeArea
            label="Input text"
            value={input}
            onChange={setInput}
            placeholder="Paste the text to search"
          />
        </Panel>

        <Panel
          title={
            response?.status === "ok"
              ? `${response.matches.length}${response.truncated ? "+" : ""} ${response.matches.length === 1 ? "match" : "matches"}`
              : "Matches"
          }
        >
          {state.status === "running" && (
            <p className="rounded-lg border border-border bg-surface px-3 py-2 text-sm text-muted-foreground">
              Running…
            </p>
          )}

          {response?.status === "invalid" && <ErrorNote>{response.error}</ErrorNote>}

          {response?.status === "timeout" && (
            <div className="flex flex-col gap-3">
              <p className="flex items-start gap-2 rounded-lg border border-danger-text/40 bg-danger-text/5 px-3 py-2 text-sm text-foreground">
                <Timer className="mt-0.5 size-4 shrink-0 text-danger-text" aria-hidden />
                <span>
                  <strong>Terminated after {response.budgetMs} ms.</strong> The pattern
                  was still running, so the Worker was killed.
                </span>
              </p>
              <Note>
                This is the whole reason the tool works this way. That regex would have
                locked the page — <code className="font-mono text-xs">RegExp</code> has no
                timeout and no step limit, and a synchronous loop on the main thread
                cannot be interrupted by anything. A Worker can be, because{" "}
                <code className="font-mono text-xs">terminate()</code> kills the thread
                outright.
              </Note>
            </div>
          )}

          {response?.status === "ok" && (
            <>
              {response.matches.length === 0 ? (
                <p className="rounded-lg border border-dashed border-border-control px-3 py-6 text-center text-sm text-muted-foreground">
                  No matches.
                </p>
              ) : (
                <ol className="flex max-h-96 flex-col gap-2 overflow-y-auto">
                  {response.matches.map((match, index) => (
                    <li
                      key={`${match.start}-${index}`}
                      className="rounded-lg border border-border bg-surface px-3 py-2"
                    >
                      <div className="flex flex-wrap items-baseline gap-2">
                        <span className="font-mono text-sm text-brand-fg">
                          {match.value === "" ? (
                            <span className="text-subtle-foreground">(empty match)</span>
                          ) : (
                            match.value
                          )}
                        </span>
                        <span className="text-xs text-subtle-foreground">
                          at {match.start}–{match.end}
                        </span>
                      </div>

                      {match.groups.length > 0 && (
                        <dl className="mt-1.5 flex flex-col gap-0.5">
                          {match.groups.map((group) => (
                            <div
                              key={group.label}
                              className="flex items-baseline gap-2 text-xs"
                            >
                              <dt className="w-20 shrink-0 text-subtle-foreground">
                                {/^\d+$/.test(group.label)
                                  ? `group ${group.label}`
                                  : group.label}
                              </dt>
                              <dd className="min-w-0 break-all font-mono text-muted-foreground">
                                {group.value === undefined ? (
                                  <span className="italic">did not participate</span>
                                ) : group.value === "" ? (
                                  <span className="italic">empty</span>
                                ) : (
                                  group.value
                                )}
                              </dd>
                            </div>
                          ))}
                        </dl>
                      )}
                    </li>
                  ))}
                </ol>
              )}

              <p className="flex flex-wrap items-center gap-x-3 text-xs text-subtle-foreground">
                <span>{response.elapsedMs} ms in the Worker</span>
                <span>budget {budgetMs} ms</span>
                {response.truncated && (
                  <span className="flex items-center gap-1 text-warning-text">
                    <AlertTriangle className="size-3" aria-hidden />
                    stopped at {matchLimit} matches
                  </span>
                )}
              </p>
            </>
          )}
        </Panel>
      </SplitPane>
    </div>
  );
}
