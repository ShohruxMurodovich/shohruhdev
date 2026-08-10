import "server-only";

import { cacheLife, cacheTag } from "next/cache";
import { notFound } from "next/navigation";
import { TableOfContents } from "@/features/blog/table-of-contents";
import { getPost } from "@/lib/api/queries";
import { tags } from "@/lib/api/queries";
import { renderMarkdown } from "@/lib/content/markdown";
import { ArticleNotFoundError, renderMdxArticle } from "@/lib/content/mdx";

/**
 * The rendered article body and its table of contents, as one cached unit.
 *
 * ── WHY THIS IS A COMPONENT AND NOT A FUNCTION ──
 *
 * Rendering an article is uncached I/O: `renderMdxArticle` reads a file from disk,
 * and Shiki loads grammars on first use. Cache Components refuses to prerender a
 * page that does that outside a Suspense boundary — correctly, because it would
 * make every article request wait on a filesystem read and a compile.
 *
 * The fix could have been a `<Suspense>` around the body, but that is the wrong
 * trade for an article: it would stream the one thing the reader came for while the
 * navigation chrome renders instantly around a blank column. Making the render a
 * `use cache` boundary instead means the compiled article is part of the cache
 * entry and, for every post in `generateStaticParams`, part of the static build
 * output. The MDX compiler runs once per article per deploy rather than once per
 * request.
 *
 * It has to be a COMPONENT rather than a function returning `{ content, toc }`,
 * because a cached value is serialised as an RSC payload. An unrendered element
 * whose type is a function created at runtime — which is exactly what `evaluate`
 * produces — has no serialised form. Rendering it inside the cache scope means the
 * payload is concrete output, which does.
 *
 * That also settles where the table of contents lives: it is produced by the same
 * render pass as the body, so it is emitted here and laid out beside it, rather
 * than being extracted through a second pass that would compile the article twice.
 */
export async function Article({ slug }: { slug: string }) {
  "use cache";
  cacheTag(tags.posts, `post:${slug}`);
  cacheLife("hours");

  // The same cache entry the page already read, so this is a lookup rather than a
  // second request. The page has already called notFound() for a null, so this can
  // only be null in a race with an unpublish — which is also a 404.
  const post = await getPost(slug);
  if (!post) notFound();

  const rendered = await renderArticle(post.source, post.slug, post.body);

  return (
    /*
      The contents list is a sticky sidebar at `lg` and absent below it. On a phone
      a table of contents above the article is a screenful of links between the
      reader and the first paragraph.
    */
    <div className="flex flex-col gap-12 lg:flex-row lg:items-start lg:gap-16">
      <div id="article-body" className="prose min-w-0 flex-1">
        {rendered.content}
      </div>

      {rendered.toc.length >= 2 && (
        <aside className="hidden w-56 shrink-0 lg:sticky lg:top-24 lg:block">
          <TableOfContents toc={rendered.toc} />
        </aside>
      )}
    </div>
  );
}

/**
 * Choose a renderer from the post's SOURCE.
 *
 * This is where the security split becomes concrete, and the branch is deliberately
 * exhaustive with no fallback that renders anything:
 *
 *   file     → read the article off the local filesystem and compile it as MDX.
 *              The body is NOT in `post` — the API omits it for file-sourced posts
 *              precisely so there is no MDX string here to be tempted by, and
 *              `renderMdxArticle` has no parameter that would accept one.
 *   database → the body IS present, and goes through the sanitising Markdown
 *              pipeline, which evaluates no JSX and produces no HTML string.
 *
 * An unrecognised source renders nothing rather than guessing. A value added to the
 * enum without this file being updated must arrive as a visible blank, not as
 * content run through whichever branch happened to be the fallback.
 */
async function renderArticle(source: string, slug: string, body: string | undefined) {
  if (source === "file") {
    try {
      return await renderMdxArticle(slug);
    } catch (error) {
      // The row outlived its file. Normal after a deletion, until the sync
      // command's next run archives the row — the page has to survive the gap, and
      // a 404 is more honest than an article with no body.
      if (error instanceof ArticleNotFoundError) notFound();
      throw error;
    }
  }

  if (source === "database") {
    return renderMarkdown(body ?? "");
  }

  return { content: <></>, toc: [] };
}
