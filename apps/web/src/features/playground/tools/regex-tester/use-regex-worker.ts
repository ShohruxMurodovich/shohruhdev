"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type { RegexRequest, RegexResponse } from "./logic";

/**
 * Runs a regex in a Worker, with a kill-switch.
 *
 * ── THE WATCHDOG IS THE POINT ──
 *
 * `terminate()` is the only thing in the platform that can stop a synchronous
 * loop, and a catastrophically backtracking regex is a synchronous loop with no
 * exit. So: post the request, start a timer, and if the Worker has not replied
 * within the budget, kill it and report a timeout.
 *
 * A terminated Worker cannot be reused, so a fresh one is spawned for the next
 * run. That is cheap — the Worker's module is a few hundred bytes — and it is the
 * only correct behaviour: a Worker killed mid-execution has no defined state.
 *
 * The budget is 250 ms. Long enough that no reasonable pattern on a reasonable
 * input hits it; short enough that a runaway one is stopped before the visitor
 * notices anything beyond a message.
 */

const budgetMs = 250;

export type RunState =
  | { status: "idle" }
  | { status: "running" }
  | { status: "done"; response: RegexResponse };

export function useRegexWorker() {
  const [state, setState] = useState<RunState>({ status: "idle" });

  const workerRef = useRef<Worker | null>(null);
  const timerRef = useRef<ReturnType<typeof setTimeout>>(undefined);
  /**
   * Guards against a stale reply.
   *
   * Runs are fired on every keystroke. Without a token, a slow run's response can
   * arrive after a later, faster one and overwrite it with older results — the
   * classic race in any debounced async UI.
   */
  const runIdRef = useRef(0);

  const disposeWorker = useCallback(() => {
    workerRef.current?.terminate();
    workerRef.current = null;
  }, []);

  // Kills the Worker and cancels the watchdog on unmount. Without this, navigating
  // away mid-run leaves a thread spinning for the life of the tab.
  useEffect(() => {
    return () => {
      clearTimeout(timerRef.current);
      disposeWorker();
    };
  }, [disposeWorker]);

  const run = useCallback(
    (request: RegexRequest) => {
      clearTimeout(timerRef.current);
      // Always a fresh Worker. The previous one may still be spinning on a
      // pathological pattern, and there is no way to ask it to stop.
      disposeWorker();

      const runId = ++runIdRef.current;

      let worker: Worker;
      try {
        /**
         * `new URL(..., import.meta.url)` is the form bundlers recognise: it is
         * what tells Turbopack to emit the Worker as its own chunk and rewrite
         * the path. A bare string would be resolved at runtime against the
         * document, and 404 in production where filenames are hashed.
         */
        worker = new Worker(new URL("./worker.ts", import.meta.url), {
          type: "module",
        });
      } catch (error) {
        setState({
          status: "done",
          response: {
            status: "invalid",
            error:
              error instanceof Error
                ? `Could not start the Worker: ${error.message}`
                : "Could not start the Worker.",
          },
        });
        return;
      }

      workerRef.current = worker;
      setState({ status: "running" });

      worker.addEventListener("message", (event: MessageEvent<RegexResponse>) => {
        if (runId !== runIdRef.current) return; // a superseded run
        clearTimeout(timerRef.current);
        setState({ status: "done", response: event.data });
        disposeWorker();
      });

      worker.addEventListener("error", (event) => {
        if (runId !== runIdRef.current) return;
        clearTimeout(timerRef.current);
        setState({
          status: "done",
          response: { status: "invalid", error: event.message || "The Worker failed." },
        });
        disposeWorker();
      });

      timerRef.current = setTimeout(() => {
        if (runId !== runIdRef.current) return;
        // THE KILL SWITCH.
        disposeWorker();
        setState({ status: "done", response: { status: "timeout", budgetMs } });
      }, budgetMs);

      // The watchdog is armed BEFORE the work is dispatched, not after. Posting
      // first would leave a window — small, but real — in which a pathological
      // pattern is already running with nothing scheduled to stop it.
      worker.postMessage(request);
    },
    [disposeWorker],
  );

  return { state, run, budgetMs };
}
