/// <reference lib="webworker" />

import { runRegex, type RegexRequest, type RegexResponse } from "./logic";

/**
 * The regex Worker.
 *
 * Deliberately tiny: receive a request, run it, post the result. All the logic is
 * in `logic.ts` so it can be tested without spawning a Worker.
 *
 * This thread is EXPECTED to hang. That is not a failure mode to guard against
 * here — it is the design. A pattern like `(a+)+$` against a non-matching string
 * backtracks exponentially, `RegExp` has no timeout, and no amount of care inside
 * this file can interrupt it. The main thread's watchdog calls `terminate()`,
 * which is the only mechanism in the platform that can stop a synchronous loop.
 *
 * Which is also why this Worker holds no state between messages: it may be killed
 * at any moment, so there is nothing worth keeping in it.
 */

self.addEventListener("message", (event: MessageEvent<RegexRequest>) => {
  let response: RegexResponse;

  try {
    response = runRegex(event.data);
  } catch (error) {
    // A pattern that compiles but throws while executing — a `v`-flag set
    // operation on an older engine, for instance. Reported rather than left to
    // become a silent timeout, which would blame the wrong thing.
    response = {
      status: "invalid",
      error: error instanceof Error ? error.message : String(error),
    };
  }

  self.postMessage(response);
});
