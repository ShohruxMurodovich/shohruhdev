import { getPosts } from "@/lib/api/queries";
import { renderRssFeed } from "@/lib/seo/feed";
import { siteUrl } from "@/lib/env";

/**
 * The RSS feed.
 *
 * A Route Handler at /blog/rss.xml. It sits inside the (site) group for locality
 * with the pages it describes, which costs nothing — route handlers do not use
 * layouts.
 *
 * Next resolves static segments before dynamic ones, so `rss.xml` is matched here
 * and never by the sibling `[slug]`.
 */

/** How many posts the feed carries. */
const feedSize = 20;

export async function GET() {
  // getPosts is a `use cache` reader, so the feed is generated at build time and
  // shares its cache entry with the blog index rather than re-fetching.
  const posts = await getPosts({ page: 1, perPage: feedSize });

  const body = renderRssFeed({
    title: "Shohrux Abdullaev — Writing",
    description:
      "Notes on building production systems: Postgres behaviour worth knowing, security boundaries that hold, and the failures that stay quiet.",
    siteUrl,
    feedUrl: `${siteUrl}/blog/rss.xml`,
    items: posts.items.map((post) => ({
      title: post.title,
      link: `${siteUrl}/blog/${post.slug}`,
      /**
       * The excerpt, not the article body.
       *
       * Full-text feeds mean rendering every post to HTML at feed-build time,
       * which for the file-sourced posts would mean compiling MDX for twenty
       * articles on a route nobody looks at. An excerpt plus a link is also what
       * makes the view count and the comments on this site meaningful, and it is
       * what most technical blogs ship.
       */
      description: post.excerpt,
      published: post.published_at,
      categories: post.tags.map((tag) => tag.name),
    })),
  });

  return new Response(body, {
    headers: {
      // `charset=utf-8` explicitly. Without it a reader may fall back to
      // ISO-8859-1 and mangle every non-ASCII character — the é in "résumé"
      // being the one on this site that would show up first.
      "Content-Type": "application/rss+xml; charset=utf-8",
      // An hour fresh, a day stale-while-revalidate. A feed reader polls on its
      // own schedule and does not need the newest post the second it lands;
      // serving a stale copy while refreshing keeps every poll fast.
      "Cache-Control": "public, max-age=3600, stale-while-revalidate=86400",
    },
  });
}
