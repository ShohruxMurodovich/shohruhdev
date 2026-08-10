import "server-only";

import type { ReactElement } from "react";
import type { Root as HastRoot } from "hast";
import { Fragment, jsx, jsxs } from "react/jsx-runtime";
import { toJsxRuntime } from "hast-util-to-jsx-runtime";
import rehypeSanitize from "rehype-sanitize";
import rehypeSlug from "rehype-slug";
import remarkGfm from "remark-gfm";
import remarkParse from "remark-parse";
import remarkRehype from "remark-rehype";
import { unified } from "unified";
import rehypeShikiFromHighlighter from "@shikijs/rehype/core";

import { siteUrl } from "@/lib/env";
import { proseComponents } from "@/components/mdx/components";
import { rehypeCollectToc, type TocEntry } from "@/lib/content/toc";
import {
  rehypeMarkExternalLinks,
  remarkHtmlAsText,
  sanitizeSchema,
} from "@/lib/content/sanitize";
import { fallbackLanguage, getHighlighter, shikiThemes } from "@/lib/content/shiki";

/**
 * The UNTRUSTED content path.
 *
 * Renders a Markdown string that arrived over the network — a post whose `source`
 * is `database`, or a project's case-study body. Everything about this pipeline
 * assumes the input may be hostile.
 *
 * Three properties hold by construction:
 *
 *  1. **No JSX is evaluated.** This is Markdown, not MDX. There is no compiler and
 *     no `new Function` anywhere in the chain.
 *  2. **No HTML string is ever produced.** The tree goes straight from hast to
 *     React elements, so `dangerouslySetInnerHTML` has nothing to be called with.
 *  3. **The tree is sanitised before anything decorates it.**
 *
 * The counterpart is `mdx.tsx`, which compiles JSX — and which cannot be handed a
 * string at all.
 */

/** A rendered article body plus the headings found in it. */
export type RenderedContent = {
  content: ReactElement;
  toc: TocEntry[];
};

/**
 * Render untrusted Markdown to React elements.
 *
 * The plugin ORDER is the security property, not the plugin list:
 *
 *   remark-parse         → text to mdast
 *   remarkHtmlAsText     → raw HTML becomes literal text, before it can be parsed
 *   remark-gfm           → tables, strikethrough, task lists, autolinks
 *   remark-rehype        → mdast to hast, WITHOUT allowDangerousHtml
 *   rehype-sanitize      → the allowlist, applied to the raw tree
 *   rehype-slug          → heading ids
 *   rehypeCollectToc     → read the ids the previous step assigned
 *   rehypeMarkExternalLinks
 *   rehype-shiki         → highlight, AFTER sanitising
 *   toJsxRuntime         → React elements
 *
 * Sanitising before Shiki is what lets the schema forbid `style` outright. Shiki
 * emits inline custom properties for its two themes; if it ran first, the schema
 * would have to permit `style` on every span, and an attacker's stored `style`
 * would ride through on the same permission.
 */
export async function renderMarkdown(source: string): Promise<RenderedContent> {
  const toc: TocEntry[] = [];

  if (!source.trim()) {
    return { content: <></>, toc };
  }

  const highlighter = await getHighlighter();

  const processor = unified()
    .use(remarkParse)
    .use(remarkHtmlAsText)
    .use(remarkGfm)
    // allowDangerousHtml is absent, which is the default and is restated here only
    // because its absence is the point: with it on, raw HTML would survive into
    // the hast tree as real elements.
    .use(remarkRehype)
    .use(rehypeSanitize, sanitizeSchema)
    .use(rehypeSlug)
    .use(rehypeCollectToc, { into: toc })
    .use(rehypeMarkExternalLinks, { siteOrigin: siteUrl })
    .use(rehypeShikiFromHighlighter, highlighter, {
      themes: shikiThemes,
      // Emit both palettes as CSS variables rather than baking one in, so the
      // client-side theme toggle switches code blocks with everything else.
      defaultColor: false,
      // An unknown language renders as plain text instead of throwing. A fence
      // tagged `elixir` in a post must not take down the page it is on.
      fallbackLanguage,
      // Reached when a grammar fails mid-highlight rather than being missing.
      // Swallowed on purpose: the fence still renders unhighlighted, and an
      // article is worth more than its colours.
      onError: () => {},
    });

  // parse() then run(), rather than process(). There is no stringifier on this
  // processor and there must not be one: process() would want to serialise the
  // tree back to an HTML string, which is precisely the artefact this pipeline
  // exists to never produce.
  const tree = (await processor.run(processor.parse(source))) as HastRoot;

  return {
    content: toJsxRuntime(tree, {
      Fragment,
      jsx,
      jsxs,
      components: proseComponents,
      // Element props arrive as React props (className, htmlFor) rather than as
      // HTML attribute names, which is what lets the component map above be
      // ordinary React components.
      elementAttributeNameCase: "react",
      stylePropertyNameCase: "dom",
    }),
    toc,
  };
}
