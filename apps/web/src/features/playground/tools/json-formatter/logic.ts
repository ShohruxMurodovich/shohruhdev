/**
 * JSON formatting, and — the part that actually matters — a usable parse error.
 *
 * `JSON.parse` throws a message that varies by engine and, at best, gives a
 * character offset. "Unexpected token } in JSON at position 1847" is not something
 * you can act on without counting. This module turns the offset into a line, a
 * column and the offending line itself with a caret under it.
 *
 * Pure: no DOM, no React. The UI is a thin shell over these functions, and the
 * tests exercise them directly.
 */

export type FormatOptions = {
  /** Spaces per level, or 0 for tab-indented. */
  indent: number;
  /** Sort object keys recursively. */
  sortKeys: boolean;
};

export type ParseFailure = {
  message: string;
  /** 1-based. */
  line: number;
  /** 1-based. */
  column: number;
  /** The offending line, for display. */
  excerpt: string;
  /** Spaces then a caret, aligned under `column`. */
  pointer: string;
};

export type FormatResult =
  { ok: true; value: string; bytes: number } | { ok: false; error: ParseFailure };

/** Parse, then re-serialise with the given options. */
export function formatJson(source: string, options: FormatOptions): FormatResult {
  const parsed = parseJson(source);
  if (!parsed.ok) return parsed;

  const value = options.sortKeys ? sortDeep(parsed.value) : parsed.value;
  const indent = options.indent === 0 ? "\t" : options.indent;

  const text = JSON.stringify(value, null, indent);
  return { ok: true, value: text, bytes: byteLength(text) };
}

/** Parse, then re-serialise on one line. */
export function minifyJson(source: string, sortKeys = false): FormatResult {
  const parsed = parseJson(source);
  if (!parsed.ok) return parsed;

  const value = sortKeys ? sortDeep(parsed.value) : parsed.value;
  const text = JSON.stringify(value);
  return { ok: true, value: text, bytes: byteLength(text) };
}

type ParseResult = { ok: true; value: unknown } | { ok: false; error: ParseFailure };

/** Parse with a diagnosable error. */
export function parseJson(source: string): ParseResult {
  if (source.trim() === "") {
    return {
      ok: false,
      error: {
        message: "Nothing to parse.",
        line: 1,
        column: 1,
        excerpt: "",
        pointer: "",
      },
    };
  }

  try {
    return { ok: true, value: JSON.parse(source) };
  } catch (error) {
    return { ok: false, error: describeParseError(source, error) };
  }
}

/**
 * Turn an engine's parse error into a location.
 *
 * The offset has to be dug out of the message, because `SyntaxError` carries no
 * structured position and the wording differs between engines — and, as it turns
 * out, between versions of the same engine. FOUR shapes are handled:
 *
 *   1. `… at position 12`                     — V8, older
 *   2. `… at position 12 (line 2 column 5)`   — V8, newer
 *   3. `… at line 2 column 5 …`               — SpiderMonkey
 *   4. `Unexpected token ',', ..."b": ,\n}" is not valid JSON`
 *                                             — V8 since ~11.4, NO position at all
 *
 * The fourth is the one that matters and the one this originally got wrong. Recent
 * V8 replaced the offset with a quoted excerpt of the surrounding text for several
 * error kinds, so the "position" regex finds nothing and the caret lands on line 1
 * — which is worse than useless, because it points confidently at the wrong place.
 *
 * The excerpt is a usable substitute: locating it in the source recovers the offset
 * exactly. When even that fails, the message is returned with no position rather
 * than a fabricated one.
 */
function describeParseError(source: string, error: unknown): ParseFailure {
  const raw = error instanceof Error ? error.message : String(error);

  let line: number | undefined;
  let column: number | undefined;

  const lineColumn = /line (\d+) column (\d+)/i.exec(raw);
  const position = /position (\d+)/i.exec(raw);

  if (lineColumn) {
    line = Number(lineColumn[1]);
    column = Number(lineColumn[2]);
  } else if (position) {
    ({ line, column } = offsetToLineColumn(source, Number(position[1])));
  } else {
    const offset = offsetFromExcerpt(source, raw);
    if (offset !== undefined) ({ line, column } = offsetToLineColumn(source, offset));
  }

  if (line === undefined || column === undefined) {
    return { message: tidy(raw), line: 1, column: 1, excerpt: "", pointer: "" };
  }

  const lines = source.split("\n");
  // Clamped: an offset one past the end (the common "unexpected end of input")
  // resolves to a line number that does not exist.
  const excerpt = lines[Math.min(line, lines.length) - 1] ?? "";

  return {
    message: tidy(raw),
    line,
    column,
    excerpt,
    // Tabs are preserved in the pointer so the caret stays aligned in a
    // tab-indented document — replacing them with spaces would shift it.
    pointer:
      excerpt
        .slice(0, Math.max(column - 1, 0))
        .replace(/[^\t]/g, " ")
        .slice(0, 200) + "^",
  };
}

/** Convert a character offset to a 1-based line and column. */
export function offsetToLineColumn(
  source: string,
  offset: number,
): { line: number; column: number } {
  const bounded = Math.max(0, Math.min(offset, source.length));
  let line = 1;
  let lastBreak = -1;

  for (let i = 0; i < bounded; i++) {
    if (source[i] === "\n") {
      line++;
      lastBreak = i;
    }
  }
  return { line, column: bounded - lastBreak };
}

/**
 * Recover an offset from V8's quoted excerpt.
 *
 * Recent V8 reports, for example:
 *
 *   Unexpected token ',', ..."1,\n  "b": ,\n}" is not valid JSON
 *   Unexpected token 'x', "xyz"... is not valid JSON
 *
 * The quoted run is a verbatim slice of the input, so finding it gives the offset.
 * The leading `...` means the excerpt starts mid-document and the error is at its
 * END; a trailing `...` means it starts at the beginning and the error is at its
 * START. Both are handled, because guessing wrong puts the caret at the far end of
 * a three-line excerpt.
 */
function offsetFromExcerpt(source: string, message: string): number | undefined {
  const quoted = /(\.\.\.)?"((?:[^"\\]|\\.)*)"(\.\.\.)?\s*is not valid JSON/.exec(
    message,
  );
  if (!quoted) return undefined;

  const [, leadingEllipsis, escaped] = quoted;

  // The message escapes newlines and quotes; unescaping restores the literal text
  // that appears in the source.
  const excerpt = escaped
    .replace(/\\n/g, "\n")
    .replace(/\\r/g, "\r")
    .replace(/\\t/g, "\t")
    .replace(/\\"/g, '"')
    .replace(/\\\\/g, "\\");

  if (excerpt === "") return undefined;

  const index = source.indexOf(excerpt);
  if (index === -1) return undefined;

  // Truncated at the front → the problem is at the end of the excerpt.
  return leadingEllipsis ? index + excerpt.length - 1 : index;
}

/** Strip the engine's position suffix — it is shown separately and better. */
function tidy(message: string): string {
  return message
    .replace(/\s*in JSON at position \d+.*$/i, "")
    .replace(/\s*at line \d+ column \d+.*$/i, "")
    .replace(/\s*,?\s*(\.\.\.)?"(?:[^"\\]|\\.)*"(\.\.\.)?\s*is not valid JSON\.?$/i, "")
    .replace(/^JSON\.parse:\s*/i, "")
    .trim();
}

/**
 * Sort object keys recursively.
 *
 * Arrays keep their order — element order in a JSON array is data, and sorting it
 * would change the document's meaning rather than its formatting.
 */
export function sortDeep(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(sortDeep);

  // `typeof null === "object"`, so the null check has to come first or every null
  // becomes an empty object.
  if (value === null || typeof value !== "object") return value;

  const entries = Object.entries(value as Record<string, unknown>);
  // localeCompare would order keys by the visitor's locale, so the same document
  // would sort differently on different machines. Codepoint order is stable.
  entries.sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));

  const out: Record<string, unknown> = {};
  for (const [key, item] of entries) out[key] = sortDeep(item);
  return out;
}

/** Byte length in UTF-8 — what a payload actually costs, not its character count. */
export function byteLength(text: string): number {
  // Available in every browser and in Node; avoids Buffer, which is Node-only.
  return new TextEncoder().encode(text).length;
}

/** A short summary of the parsed value, for the stats row. */
export function describeShape(value: unknown): string {
  if (Array.isArray(value)) {
    return `array · ${value.length} ${value.length === 1 ? "item" : "items"}`;
  }
  if (value === null) return "null";
  if (typeof value === "object") {
    const n = Object.keys(value as object).length;
    return `object · ${n} ${n === 1 ? "key" : "keys"}`;
  }
  return typeof value;
}

/** Count nodes and depth, which is what tells you a payload is pathological. */
export function measure(value: unknown): { nodes: number; depth: number } {
  let nodes = 0;
  let depth = 0;

  // Iterative with an explicit stack, not recursion: a deeply nested document is
  // exactly the input a developer pastes here to find out why it broke something
  // else, and blowing the call stack would be an unhelpful way to answer.
  const stack: { value: unknown; level: number }[] = [{ value, level: 1 }];

  while (stack.length > 0) {
    const { value: current, level } = stack.pop()!;
    nodes++;
    if (level > depth) depth = level;

    if (Array.isArray(current)) {
      for (const item of current) stack.push({ value: item, level: level + 1 });
    } else if (current !== null && typeof current === "object") {
      for (const item of Object.values(current)) {
        stack.push({ value: item, level: level + 1 });
      }
    }
  }

  return { nodes, depth };
}
