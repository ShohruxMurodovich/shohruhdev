/**
 * Regex matching, and the protocol for running it somewhere it cannot do damage.
 *
 * ── WHY THIS NEEDS A WORKER ──
 *
 * `/(a+)+$/.test("aaaaaaaaaaaaaaaaaaaaaaaaaaaaX")` does not return. Not slowly —
 * the backtracking is exponential in the input length, so a pattern a visitor
 * types by accident locks the main thread and the only recovery is closing the
 * tab. JavaScript's RegExp has no timeout and no step limit.
 *
 * A Worker is the only place a runaway regex can be stopped, because
 * `worker.terminate()` kills it mid-execution. Nothing else in the platform can
 * interrupt a synchronous loop.
 *
 * This module holds the pure parts — the message shapes and the matcher itself —
 * so both the Worker and the tests can use them without a DOM.
 */

export type MatchGroup = {
  /** 1-based index, or the name for a named group. */
  label: string;
  value: string | undefined;
  start?: number;
  end?: number;
};

export type Match = {
  value: string;
  start: number;
  end: number;
  groups: MatchGroup[];
};

export type RegexRequest = {
  pattern: string;
  flags: string;
  input: string;
  /** Stop after this many matches. */
  limit: number;
};

export type RegexResponse =
  | { status: "ok"; matches: Match[]; truncated: boolean; elapsedMs: number }
  | { status: "invalid"; error: string }
  | { status: "timeout"; budgetMs: number };

/**
 * Run the pattern.
 *
 * Called inside the Worker. It has no timeout of its own — it cannot have one,
 * which is the whole reason for the Worker — so the caller's watchdog is the only
 * thing standing between a bad pattern and a dead thread.
 */
export function runRegex(request: RegexRequest): RegexResponse {
  let regex: RegExp;
  try {
    regex = buildRegex(request.pattern, request.flags);
  } catch (error) {
    return {
      status: "invalid",
      error: error instanceof Error ? error.message : String(error),
    };
  }

  const started = Date.now();
  const matches: Match[] = [];
  let truncated = false;

  if (!regex.global) {
    // Without /g there is at most one match, and exec would return the same one
    // forever in a loop.
    const found = regex.exec(request.input);
    if (found) matches.push(toMatch(found));
    return { status: "ok", matches, truncated: false, elapsedMs: Date.now() - started };
  }

  let found: RegExpExecArray | null;
  while ((found = regex.exec(request.input)) !== null) {
    matches.push(toMatch(found));

    if (found[0] === "") {
      // A zero-length match does not advance lastIndex, so `/(?:)/g` or `/a*/g`
      // would loop forever. Nudging it is what the spec's own iterator does.
      regex.lastIndex++;
    }
    if (matches.length >= request.limit) {
      truncated = true;
      break;
    }
  }

  return { status: "ok", matches, truncated, elapsedMs: Date.now() - started };
}

/**
 * Build the RegExp, rejecting flags this tool does not support.
 *
 * `d` is added unconditionally: it makes `exec` return `indices`, which is what
 * lets the UI highlight each capture group separately rather than just the whole
 * match. It has been in every browser since 2022.
 */
export function buildRegex(pattern: string, flags: string): RegExp {
  const allowed = new Set([..."gimsuyv"]);
  for (const flag of flags) {
    if (!allowed.has(flag)) {
      throw new SyntaxError(`Unsupported flag: ${flag}`);
    }
  }
  // `u` and `v` are mutually exclusive; requesting both throws a less clear error.
  if (flags.includes("u") && flags.includes("v")) {
    throw new SyntaxError("The u and v flags cannot be combined.");
  }
  return new RegExp(pattern, flags.includes("d") ? flags : flags + "d");
}

function toMatch(found: RegExpExecArray): Match {
  const indices = (found as RegExpExecArray & { indices?: (number[] | undefined)[] })
    .indices;

  const groups: MatchGroup[] = [];

  for (let i = 1; i < found.length; i++) {
    const span = indices?.[i];
    groups.push({
      label: String(i),
      value: found[i],
      start: span?.[0],
      end: span?.[1],
    });
  }

  if (found.groups) {
    const namedSpans = (
      indices as (number[] | undefined)[] & {
        groups?: Record<string, number[] | undefined>;
      }
    )?.groups;

    for (const [name, value] of Object.entries(found.groups)) {
      const span = namedSpans?.[name];
      groups.push({ label: name, value, start: span?.[0], end: span?.[1] });
    }
  }

  return {
    value: found[0],
    start: found.index,
    end: found.index + found[0].length,
    groups,
  };
}

/**
 * Patterns that are known to backtrack catastrophically.
 *
 * A heuristic, and deliberately a shallow one: deciding whether a regex is
 * exponential is undecidable in general, and a clever static analysis here would
 * be a second thing that can be wrong. It exists to WARN BEFORE running, not to
 * decide — the Worker's watchdog is the actual protection.
 */
export function looksCatastrophic(pattern: string): boolean {
  // Nested quantifiers: (a+)+ , (a*)* , (a+)* — the classic shapes.
  return /\([^)]*[+*]\)[+*]/.test(pattern) || /\([^)]*\{\d+,\}\)[+*]/.test(pattern);
}

/** The example patterns offered in the UI. */
export const regexExamples: {
  label: string;
  pattern: string;
  flags: string;
  input: string;
}[] = [
  {
    label: "Email addresses",
    pattern: "[\\w.+-]+@[\\w-]+\\.[\\w.]+",
    flags: "g",
    input: "Write to shohrux.job@gmail.com or to hello+tag@example.co.uk.",
  },
  {
    label: "Named groups",
    pattern: "(?<year>\\d{4})-(?<month>\\d{2})-(?<day>\\d{2})",
    flags: "g",
    input: "Published 2026-08-04, updated 2026-08-10.",
  },
  {
    label: "Catastrophic backtracking",
    pattern: "(a+)+$",
    flags: "",
    input: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaX",
  },
];
