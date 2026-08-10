import "server-only";

import { createHighlighter, type Highlighter } from "shiki";

/**
 * The syntax highlighter, as a module singleton.
 *
 * Shiki loads a TextMate grammar per language plus a regex engine, which is
 * hundreds of milliseconds and several megabytes of parsed JSON. Creating one per
 * article turns a fast build into a slow one and a fast request into a slow one;
 * creating one per process amortises it to nothing.
 *
 * `server-only` at the top is not decoration. Shiki's grammars are large, and a
 * stray import from a Client Component would pull the whole set into the browser
 * bundle — a mistake that is invisible until someone looks at a bundle report. The
 * import makes it a build error instead.
 */

/**
 * The languages a code fence may request.
 *
 * An ALLOWLIST rather than Shiki's full set of 200+, for two reasons:
 *
 *  1. Cost. Every language here is a grammar loaded at startup. The full set is
 *     tens of megabytes of JSON to parse for languages nothing on this site uses.
 *  2. Input. A fence's language comes from the article source, and for a
 *     database-authored post that is untrusted input reaching a loader. A closed
 *     set means an unknown value is answered from a map rather than by attempting
 *     to resolve a grammar by name.
 *
 * Adding a language is one line here plus the grammar it costs. That trade is
 * meant to be a conscious one.
 */
export const highlightLanguages = [
  "bash",
  "css",
  "diff",
  "go",
  "html",
  "javascript",
  "json",
  "jsx",
  "makefile",
  "markdown",
  "python",
  "sql",
  "tsx",
  "typescript",
  "yaml",
] as const;

/**
 * Aliases callers actually type, mapped to the grammar that serves them.
 *
 * Shiki knows most of these itself, but resolving them here keeps the allowlist
 * check and the alias table in one place — otherwise `js` passes the allowlist
 * check by not being in it, and fails later inside Shiki.
 */
const languageAliases: Record<string, (typeof highlightLanguages)[number]> = {
  js: "javascript",
  ts: "typescript",
  sh: "bash",
  shell: "bash",
  zsh: "bash",
  yml: "yaml",
  md: "markdown",
  py: "python",
  golang: "go",
  postgres: "sql",
  psql: "sql",
  make: "makefile",
};

/**
 * The fallback for an unrecognised language.
 *
 * `text` renders the code verbatim with no colour, which is the correct
 * degradation: an article with a fence tagged `elixir` should show the code, not
 * fail to render. Shiki treats it as a real language, so no special-casing is
 * needed downstream.
 */
export const fallbackLanguage = "text";

/** Resolve a fence's language tag to a loaded grammar, or the fallback. */
export function resolveLanguage(requested: string | undefined): string {
  if (!requested) return fallbackLanguage;

  const normalised = requested.toLowerCase().trim();
  const aliased = languageAliases[normalised];
  if (aliased) return aliased;

  return (highlightLanguages as readonly string[]).includes(normalised)
    ? normalised
    : fallbackLanguage;
}

/**
 * Light and dark themes, emitted together.
 *
 * Both are produced in one pass as CSS custom properties (`--shiki-light`,
 * `--shiki-dark`) rather than highlighting twice or picking a theme at build time.
 * The theme toggle on this site is instant and client-side, so a build-time choice
 * would leave code blocks in the wrong palette until a reload — the one part of
 * the page that visibly failed to switch.
 */
export const shikiThemes = {
  light: "github-light-default",
  dark: "github-dark-default",
} as const;

/**
 * A PROMISE, cached at module scope, not an awaited value.
 *
 * Two articles rendering concurrently both reach this before either finishes
 * loading. Caching the promise means the second awaits the first's work; caching
 * the resolved highlighter would mean both see `undefined`, both start a load, and
 * the grammars are parsed twice.
 */
let highlighterPromise: Promise<Highlighter> | undefined;

/** The shared highlighter, created on first use. */
export function getHighlighter(): Promise<Highlighter> {
  highlighterPromise ??= createHighlighter({
    themes: [shikiThemes.light, shikiThemes.dark],
    langs: [...highlightLanguages],
  });
  return highlighterPromise;
}
