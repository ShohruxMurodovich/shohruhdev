/**
 * The shape of terminal output.
 *
 * Commands return STRUCTURED segments, never HTML strings. That is not ceremony:
 * a terminal renders data that includes a person's bio, project summaries and blog
 * titles — all of it ultimately database-authored — and a command that returned
 * markup would put an HTML-injection surface behind every one of them.
 *
 * Segments also make links real `<a>` elements rather than text that looks like a
 * URL, which is the difference between a terminal you can click through and a
 * terminal you have to retype from.
 */

/** Semantic colour, resolved to a token by the renderer. */
export type Tone =
  "default" | "muted" | "subtle" | "brand" | "success" | "warning" | "danger";

export type Segment =
  | { kind: "text"; value: string; tone?: Tone; bold?: boolean }
  /** An internal route. Rendered as a Link, so navigation is client-side. */
  | { kind: "route"; href: string; label: string }
  /** An external URL. Rendered with rel="noopener noreferrer". */
  | { kind: "external"; href: string; label: string };

/** One line of output. An empty segment list is a blank line. */
export type Line = Segment[];

// ---------------------------------------------------------------------------
// builders
//
// Terse on purpose: a command body reads as its output when the scaffolding is
// this short, and every command in the registry is easier to check against what
// it claims to print.
// ---------------------------------------------------------------------------

/** A line of plain text. */
export function text(value: string, tone: Tone = "default"): Line {
  return [{ kind: "text", value, tone }];
}

/** A bold line — used for headings within output. */
export function heading(value: string): Line {
  return [{ kind: "text", value, tone: "brand", bold: true }];
}

/** A blank line. */
export function blank(): Line {
  return [];
}

/** A `label   value` row, with the label padded to a column. */
export function row(label: string, value: string, width = 14): Line {
  return [
    { kind: "text", value: label.padEnd(width), tone: "subtle" },
    { kind: "text", value, tone: "default" },
  ];
}

/** A row whose value is an internal link. */
export function routeRow(
  label: string,
  href: string,
  linkLabel: string,
  width = 14,
): Line {
  return [
    { kind: "text", value: label.padEnd(width), tone: "subtle" },
    { kind: "route", href, label: linkLabel },
  ];
}

/** A bullet with an internal link and a trailing description. */
export function bullet(href: string, label: string, description?: string): Line {
  const segments: Segment[] = [
    { kind: "text", value: "  · ", tone: "subtle" },
    { kind: "route", href, label },
  ];
  if (description) {
    segments.push({ kind: "text", value: ` — ${description}`, tone: "muted" });
  }
  return segments;
}

/** An error line. */
export function error(value: string): Line {
  return [{ kind: "text", value, tone: "danger" }];
}

/**
 * Flatten a line to plain text.
 *
 * Used for the live region and for the copy-transcript action. A screen reader
 * announcing "link, projects" mid-sentence is worse than the words, and a copied
 * transcript should paste as the text somebody saw.
 */
export function lineToString(line: Line): string {
  return line
    .map((segment) => (segment.kind === "text" ? segment.value : segment.label))
    .join("");
}
