/**
 * A SQL formatter.
 *
 * Hand-written rather than `sql-formatter`, which is 3 MB unpacked because it
 * carries a grammar per dialect. This is a lazily-loaded browser tool; three
 * megabytes to indent a SELECT is the wrong trade.
 *
 * ── WHAT MAKES THIS MORE THAN A REGEX ──
 *
 * The tokeniser is the whole point. A naive formatter that uppercases keywords and
 * breaks on commas will happily rewrite the inside of a string literal, mangle a
 * `--` that appears in a URL inside quotes, and destroy dollar-quoted function
 * bodies. Every literal, comment and quoted identifier here is captured as one
 * atomic token and re-emitted byte-for-byte.
 *
 * Pure: no DOM, no React.
 */

export type FormatOptions = {
  /** Spaces per indent level. */
  indent: number;
  /** Uppercase reserved words. Identifiers are never touched. */
  uppercaseKeywords: boolean;
};

/** Clauses that start a new line at the current indent level. */
const topLevelKeywords = new Set([
  "select",
  "from",
  "where",
  "order",
  "group",
  "having",
  "limit",
  "offset",
  "union",
  "intersect",
  "except",
  "insert",
  "update",
  "delete",
  "values",
  "returning",
  "with",
  "window",
  "fetch",
]);

/** Words that start a new line indented one level in. */
const joinKeywords = new Set([
  "join",
  "inner",
  "left",
  "right",
  "full",
  "cross",
  "natural",
  "lateral",
]);

/** Reserved words, for the uppercasing pass. Not exhaustive — deliberately. */
const keywords = new Set([
  ...topLevelKeywords,
  ...joinKeywords,
  "and",
  "or",
  "not",
  "in",
  "is",
  "null",
  "like",
  "ilike",
  "between",
  "exists",
  "as",
  "on",
  "using",
  "distinct",
  "all",
  "any",
  "some",
  "case",
  "when",
  "then",
  "else",
  "end",
  "asc",
  "desc",
  "nulls",
  "first",
  "last",
  "by",
  "into",
  "set",
  "create",
  "table",
  "index",
  "view",
  "alter",
  "drop",
  "add",
  "column",
  "primary",
  "key",
  "foreign",
  "references",
  "unique",
  "check",
  "default",
  "constraint",
  "cascade",
  "restrict",
  "grant",
  "revoke",
  "begin",
  "commit",
  "rollback",
  "true",
  "false",
  "unknown",
  "cast",
  "over",
  "partition",
  "filter",
  "within",
  "recursive",
  "materialized",
  "conflict",
  "do",
  "nothing",
  "excluded",
]);

type Token = {
  text: string;
  kind: "word" | "string" | "comment" | "punct" | "number" | "whitespace";
};

/**
 * Split SQL into tokens.
 *
 * Exported because the tests exercise it directly: the interesting failures are
 * all tokenisation failures, and asserting on formatted output would only tell
 * you that something went wrong, not where.
 */
export function tokenize(sql: string): Token[] {
  const tokens: Token[] = [];
  let i = 0;

  while (i < sql.length) {
    const char = sql[i];

    // Whitespace collapses to a single marker; the emitter decides real spacing.
    if (/\s/.test(char)) {
      let j = i;
      while (j < sql.length && /\s/.test(sql[j])) j++;
      tokens.push({ text: sql.slice(i, j), kind: "whitespace" });
      i = j;
      continue;
    }

    // Line comment. Runs to the newline, which is NOT consumed — the emitter
    // needs to know a break follows, or the next token joins the comment.
    if (char === "-" && sql[i + 1] === "-") {
      let j = i;
      while (j < sql.length && sql[j] !== "\n") j++;
      tokens.push({ text: sql.slice(i, j), kind: "comment" });
      i = j;
      continue;
    }

    // Block comment. Postgres nests these, so a depth counter is required —
    // scanning for the first `*/` would end the token early on `/* a /* b */ c */`.
    if (char === "/" && sql[i + 1] === "*") {
      let j = i + 2;
      let depth = 1;
      while (j < sql.length && depth > 0) {
        if (sql[j] === "/" && sql[j + 1] === "*") {
          depth++;
          j += 2;
        } else if (sql[j] === "*" && sql[j + 1] === "/") {
          depth--;
          j += 2;
        } else j++;
      }
      tokens.push({ text: sql.slice(i, j), kind: "comment" });
      i = j;
      continue;
    }

    // Dollar-quoted string, e.g. $$ … $$ or $body$ … $body$. Used by every
    // Postgres function body; a formatter that reformats the inside is destructive.
    if (char === "$") {
      const tag = /^\$[A-Za-z_][A-Za-z0-9_]*\$|^\$\$/.exec(sql.slice(i));
      if (tag) {
        const close = sql.indexOf(tag[0], i + tag[0].length);
        const end = close === -1 ? sql.length : close + tag[0].length;
        tokens.push({ text: sql.slice(i, end), kind: "string" });
        i = end;
        continue;
      }
    }

    // Quoted things: '…' string, "…" identifier, `…` MySQL identifier.
    // The doubling rule ('' inside '') is what stops the token ending early on
    // an escaped quote — the single most common tokeniser bug.
    if (char === "'" || char === '"' || char === "`") {
      let j = i + 1;
      while (j < sql.length) {
        if (sql[j] === char) {
          if (sql[j + 1] === char) {
            j += 2;
            continue;
          }
          j++;
          break;
        }
        // Backslash escapes, for MySQL and for Postgres E'' strings.
        if (sql[j] === "\\" && char === "'") {
          j += 2;
          continue;
        }
        j++;
      }
      tokens.push({ text: sql.slice(i, j), kind: "string" });
      i = j;
      continue;
    }

    if (/[0-9]/.test(char)) {
      let j = i;
      while (j < sql.length && /[0-9.eE+-]/.test(sql[j])) {
        // `+`/`-` only continue the token as an exponent sign; otherwise they are
        // operators and `1-2` would become one token.
        if ((sql[j] === "+" || sql[j] === "-") && !/[eE]/.test(sql[j - 1])) break;
        j++;
      }
      tokens.push({ text: sql.slice(i, j), kind: "number" });
      i = j;
      continue;
    }

    if (/[A-Za-z_$@#]/.test(char)) {
      let j = i;
      while (j < sql.length && /[A-Za-z0-9_$@#]/.test(sql[j])) j++;
      tokens.push({ text: sql.slice(i, j), kind: "word" });
      i = j;
      continue;
    }

    // Multi-character operators, longest first so `<=` never becomes `<` then `=`.
    const operators = ["::", "||", "->>", "->", "<=", ">=", "<>", "!=", "=>"];
    const matched = operators.find((op) => sql.startsWith(op, i));
    if (matched) {
      tokens.push({ text: matched, kind: "punct" });
      i += matched.length;
      continue;
    }

    tokens.push({ text: char, kind: "punct" });
    i++;
  }

  return tokens;
}

/** Format SQL. */
export function formatSql(sql: string, options: FormatOptions): string {
  const tokens = tokenize(sql).filter((token) => token.kind !== "whitespace");
  if (tokens.length === 0) return "";

  const pad = " ".repeat(Math.max(options.indent, 1));
  const lines: string[] = [];

  let current = "";
  let depth = 0;
  // Parenthesis depth at which each indent level was opened, so a `(` that opens
  // a subquery restores the right level on its `)`.
  const parenStack: number[] = [];

  const flush = () => {
    if (current.trim() !== "")
      lines.push(pad.repeat(Math.max(depth, 0)) + current.trim());
    current = "";
  };

  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i];
    const previous = tokens[i - 1];
    const lower = token.text.toLowerCase();

    const text =
      options.uppercaseKeywords && token.kind === "word" && keywords.has(lower)
        ? token.text.toUpperCase()
        : token.text;

    if (token.kind === "comment") {
      flush();
      lines.push(pad.repeat(Math.max(depth, 0)) + text);
      continue;
    }

    if (token.kind === "word" && topLevelKeywords.has(lower)) {
      // `group`/`order` only start a clause when followed by `by`; `ORDER` also
      // appears as a column name, and breaking on it would split an expression.
      const next = tokens[i + 1]?.text.toLowerCase();
      const isClause = (lower !== "group" && lower !== "order") || next === "by";
      if (isClause && !isPartOfPhrase(previous)) {
        flush();
        current = text;
        continue;
      }
    }

    if (token.kind === "word" && joinKeywords.has(lower) && !isPartOfPhrase(previous)) {
      flush();
      current = text;
      continue;
    }

    if (token.text === "(") {
      parenStack.push(depth);
      current += (current === "" || endsWithOpen(current) ? "" : "") + "(";
      // A subquery — `(` immediately followed by SELECT or WITH — gets its own
      // indented block. A function call's parenthesis stays inline, because
      // breaking `count(*)` across three lines helps nobody.
      const next = tokens[i + 1]?.text.toLowerCase();
      if (next === "select" || next === "with") {
        flush();
        depth++;
      }
      continue;
    }

    if (token.text === ")") {
      const opened = parenStack.pop();
      if (opened !== undefined && opened < depth) {
        flush();
        depth = opened;
      }
      current += ")";
      continue;
    }

    if (token.text === ",") {
      current += ",";
      // Break after a comma only inside a clause, not inside a function call's
      // argument list — depth tracking via parenStack tells the two apart.
      if (parenStack.length === 0) flush();
      continue;
    }

    if (token.text === ";") {
      current += ";";
      flush();
      lines.push("");
      depth = 0;
      parenStack.length = 0;
      continue;
    }

    current += (needsSpace(current, text) ? " " : "") + text;
  }

  flush();

  // Collapse the blank line a trailing semicolon leaves behind.
  return lines
    .join("\n")
    .replace(/\n{3,}/g, "\n\n")
    .trim();
}

/**
 * Whether a keyword is part of a longer phrase rather than starting a clause.
 *
 * `LEFT` in `LEFT JOIN` starts one; `LEFT` in `LEFT(name, 3)` does not, and
 * neither does `FROM` in `EXTRACT(EPOCH FROM ts)` — which the preceding token
 * reveals.
 */
function isPartOfPhrase(previous: Token | undefined): boolean {
  if (!previous) return false;
  const text = previous.text.toLowerCase();
  return (
    text === "(" ||
    text === "," ||
    joinKeywords.has(text) ||
    text === "extract" ||
    text === "substring" ||
    text === "trim" ||
    text === "position"
  );
}

function endsWithOpen(text: string): boolean {
  return text.endsWith("(");
}

/** Whether a space belongs between what is emitted and what comes next. */
function needsSpace(current: string, next: string): boolean {
  if (current === "") return false;

  const last = current[current.length - 1];
  if (last === "(" || last === ".") return false;
  if (next === ")" || next === "," || next === ";" || next === ".") return false;
  if (next === "(" && /[A-Za-z0-9_"]/.test(last)) return false; // function call
  if (next === "::") return false;
  if (current.endsWith("::")) return false;
  return true;
}

/** Minify: one line, single spaces, comments dropped. */
export function minifySql(sql: string): string {
  const tokens = tokenize(sql).filter(
    (token) => token.kind !== "whitespace" && token.kind !== "comment",
  );

  let out = "";
  for (const token of tokens) {
    out += (needsSpace(out, token.text) ? " " : "") + token.text;
  }
  return out.trim();
}

export const sqlExample = `with recent as (
select p.id, p.slug, p.title, count(c.id) as comments
from blog_posts p left join comments c on c.post_id = p.id and c.status = 'approved'
where p.status = 'published' and p.published_at <= now() -- only what is live
group by p.id, p.slug, p.title
)
select slug, title, comments from recent where comments > 0 order by comments desc limit 10;`;
