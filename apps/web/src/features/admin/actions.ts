"use server";

import type { Root as HastRoot } from "hast";

import { markdownToHast } from "@/lib/content/markdown";

/**
 * Server Actions for the admin.
 *
 * There is exactly one, and it exists for a specific reason: the admin's Markdown
 * preview has to be the REAL renderer, not an approximation of it.
 */

/** How much draft text the preview will render. */
const maxPreviewBytes = 200_000;

/**
 * Render a Markdown draft to React elements.
 *
 * ── WHY THIS INSTEAD OF A WYSIWYG EDITOR ──
 *
 * The plan called for Tiptap. It is the wrong tool for this system, and the
 * reason is the storage format: a database-authored post is MARKDOWN, rendered by
 * `lib/content/markdown.tsx` through a sanitising rehype chain, precisely because
 * MDX from a database would be remote code execution.
 *
 * Putting a rich-text editor in front of that means round-tripping Markdown
 * through ProseMirror on every load and save. That conversion is lossy — GFM
 * tables, footnotes and raw autolinks all come back changed — and the WYSIWYG
 * canvas is still only an approximation of what the site will render, because the
 * site runs a different pipeline with a different sanitiser and Shiki.
 *
 * So: a plain Markdown editor, and a preview produced by calling the site's own
 * renderer. What the editor shows IS what the page will show, because it is the
 * same function.
 *
 * ── WHY A SERVER ACTION RATHER THAN AN ENDPOINT ──
 *
 * The renderer is `server-only`: it loads Shiki's grammars and the sanitiser,
 * neither of which belongs in a browser bundle. An API endpoint could run it, but
 * it would have to return an HTML STRING — and the whole design of that pipeline
 * is that no HTML string is ever produced, so `dangerouslySetInnerHTML` has
 * nothing to be called with.
 *
 * ── WHY IT RETURNS A TREE AND NOT ELEMENTS ──
 *
 * The first version returned the React element directly, which is tidier and does
 * not work. It fails at runtime with:
 *
 *   Could not find the module ".../code-block.tsx#CodeBlock" in the React Client
 *   Manifest.
 *
 * A Server Action CAN return React elements — but any Client Component inside the
 * returned tree has to be in that action's client manifest, and these components
 * are registered for the routes that render them, not for an action.
 *
 * So the division follows the trust boundary instead, which is a better place for
 * it anyway: the server does the untrusted work — parse, sanitise, highlight —
 * and returns plain JSON; the client maps tag names to components it already has.
 * No HTML string exists at any point either way.
 */
export async function previewMarkdown(source: string): Promise<HastRoot | null> {
  /*
   Bounded before rendering.

   The renderer parses, sanitises and syntax-highlights, and Shiki's cost is
   superlinear in the size of a code block. This is a Server Action reachable by
   anyone with a session, and an unbounded one is a way to spend a lot of CPU
   from a text field. The editor's own limit is far below this; the ceiling is
   for the case where it is not the editor calling.
  */
  const bounded =
    source.length > maxPreviewBytes ? source.slice(0, maxPreviewBytes) : source;

  const { tree } = await markdownToHast(bounded);
  return tree;
}
