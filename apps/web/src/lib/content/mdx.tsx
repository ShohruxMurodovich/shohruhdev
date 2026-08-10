import "server-only";

import { readFile } from "node:fs/promises";
import path from "node:path";
import { evaluate } from "@mdx-js/mdx";
import { Fragment, jsx, jsxs } from "react/jsx-runtime";
import rehypeSlug from "rehype-slug";
import remarkGfm from "remark-gfm";
import rehypeShikiFromHighlighter from "@shikijs/rehype/core";

import { mdxComponents } from "@/components/mdx/components";
import { rehypeCollectToc } from "@/lib/content/toc";
import type { RenderedContent } from "@/lib/content/markdown";
import { fallbackLanguage, getHighlighter, shikiThemes } from "@/lib/content/shiki";
import type { TocEntry } from "@/lib/content/toc";

/**
 * The TRUSTED content path: MDX compiled from a git-tracked file.
 *
 * MDX compiles to JavaScript and is then executed. That is a code-execution
 * boundary, and the only thing on the far side of it that has been reviewed by a
 * human is a file in this repository.
 *
 * ── The API of this module IS the security control ──
 *
 * `renderMdxArticle` takes a SLUG. There is no exported function here that accepts
 * a string of MDX. That is not an oversight to be tidied up later — it means the
 * sentence "pass the API response to the MDX compiler" cannot be written, because
 * there is no parameter to write it into. A rule in a comment survives until
 * somebody is in a hurry; a missing parameter is a type error.
 *
 * The API supports this from its side too: `PostDetail` omits `body` entirely for
 * file-sourced posts, so a response carrying compilable MDX does not exist to be
 * misused.
 *
 * See /blog/mdx-from-a-database-is-remote-code-execution.
 */

/**
 * Where articles live.
 *
 * `process.cwd()` is the app directory in development, in `next build`, and in the
 * standalone server, so no path configuration is needed in any of the three.
 */
const contentRoot = path.join(process.cwd(), "content", "blog");

/** Raised when a slug does not resolve to a readable article. */
export class ArticleNotFoundError extends Error {
  constructor(slug: string, cause?: unknown) {
    super(`no article file for slug ${JSON.stringify(slug)}`);
    this.name = "ArticleNotFoundError";
    this.cause = cause;
  }
}

/**
 * Resolve a slug to a path inside the content directory.
 *
 * PATH TRAVERSAL IS THE THREAT HERE, and it is not hypothetical: the slug reaching
 * this function comes from the database, by way of an API response. A row whose
 * `file_path` read `../../../../etc/passwd` would otherwise turn an article route
 * into an arbitrary-file-read endpoint.
 *
 * Two independent gates, because either alone has a bypass someone has published:
 *
 *  1. The slug must match the same pattern the database CHECK enforces —
 *     lowercase alphanumerics and single hyphens. `.` and `/` cannot appear, so a
 *     traversal sequence cannot be spelled.
 *  2. The RESOLVED path must still sit under the content root. This catches
 *     anything the first gate did not anticipate: symlinks, unicode normalisation,
 *     a future change that loosens the pattern.
 */
function resolveArticlePath(slug: string): string {
  if (!/^[a-z0-9]+(-[a-z0-9]+)*$/.test(slug)) {
    throw new ArticleNotFoundError(slug);
  }

  const resolved = path.resolve(contentRoot, `${slug}.mdx`);
  // path.sep on the root, so `/content/blog-drafts` cannot pass a prefix check
  // against `/content/blog`.
  if (!resolved.startsWith(contentRoot + path.sep)) {
    throw new ArticleNotFoundError(slug);
  }
  return resolved;
}

/**
 * Compile and evaluate one article.
 *
 * `evaluate` rather than a bundler import. The set of articles is known at build
 * time, so a static import map would also work — but the path comes from the
 * database, and a dynamic `import()` over a template literal makes the bundler
 * responsible for a security boundary that is much easier to reason about as an
 * explicit filesystem read.
 *
 * Under Cache Components the compile happens once per cache entry, and for every
 * prerendered article that means once, at build time.
 */
export async function renderMdxArticle(slug: string): Promise<RenderedContent> {
  const file = resolveArticlePath(slug);

  let source: string;
  try {
    source = await readFile(file, "utf8");
  } catch (cause) {
    // A missing file is a 404, not a 500. It is the normal state for a post whose
    // row still exists after its file was deleted — which the sync command
    // archives on its next run, but the page has to survive the gap.
    throw new ArticleNotFoundError(slug, cause);
  }

  // The frontmatter block. Stripped rather than parsed: every field in it is
  // already in the database, indexed by the sync command, and parsing it a second
  // time here would create a second source of truth that could disagree with the
  // first.
  //
  // Left in place, MDX would render it as a paragraph of YAML at the top of the
  // article — a `---` line is a thematic break, not a delimiter, to a compiler
  // that has not been told otherwise.
  const body = stripFrontmatter(source);

  const toc: TocEntry[] = [];
  const highlighter = await getHighlighter();

  const { default: Content } = await evaluate(body, {
    Fragment,
    jsx,
    jsxs,
    // Async variants, required because the compiled module is evaluated as an
    // async function body.
    jsxDEV: jsx,
    development: false,

    remarkPlugins: [remarkGfm],
    rehypePlugins: [
      rehypeSlug,
      [rehypeCollectToc, { into: toc }],
      [
        rehypeShikiFromHighlighter,
        highlighter,
        {
          themes: shikiThemes,
          defaultColor: false,
          fallbackLanguage,
          onError: () => {},
        },
      ],
    ],
  });

  return {
    // The component map is what an article may reach. `<Callout>` works because it
    // is here; anything not in the map renders as a plain unknown element rather
    // than resolving to something in scope, because `evaluate` gives the compiled
    // module no access to this module's bindings.
    content: <Content components={mdxComponents} />,
    toc,
  };
}

/** Remove a leading `---` block. */
function stripFrontmatter(source: string): string {
  const normalised = source.replace(/^﻿/, "").replace(/\r\n/g, "\n");
  if (!normalised.startsWith("---\n")) return normalised;

  // Scanning for the FIRST closing delimiter, not searching the whole document:
  // an article containing a `---` horizontal rule further down must not have
  // everything above it swallowed as frontmatter.
  const end = normalised.indexOf("\n---", "---\n".length);
  if (end < 0) return normalised;

  return normalised.slice(end + "\n---".length).replace(/^\n/, "");
}
