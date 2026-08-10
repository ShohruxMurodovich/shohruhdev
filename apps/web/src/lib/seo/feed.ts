/**
 * RSS 2.0 serialisation.
 *
 * Hand-written rather than pulled from a feed library, for one reason that
 * outweighs the usual "don't reinvent it": ESCAPING IS THE WHOLE JOB, and on a blog
 * about code every single field is full of `<`, `&`, and quotes. A dependency here
 * would mean trusting someone else's escaping for the one property that matters,
 * with no easy way to assert it. This module is forty lines and tests/feed.test.ts
 * parses its output with a real XML parser.
 *
 * Kept free of Next imports so it can be exercised in a unit test without a
 * server.
 */

export type FeedItem = {
  title: string;
  link: string;
  description: string;
  /** RFC 3339, as the API returns it. Converted to RFC 822 for the feed. */
  published: string;
  categories?: string[];
};

export type FeedOptions = {
  title: string;
  description: string;
  siteUrl: string;
  feedUrl: string;
  language?: string;
  items: FeedItem[];
};

/**
 * Escape a string for use as XML character data or an attribute value.
 *
 * All five predefined entities, unconditionally. Escaping "only what is needed per
 * context" means deciding what is needed per context, and the decision is wrong the
 * first time a title contains an apostrophe inside an attribute.
 *
 * Note the ORDER: `&` first. Escaping it after the others would turn the `&` in
 * `&lt;` into `&amp;lt;` and double-escape the whole document.
 */
export function escapeXml(value: string): string {
  return value
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&apos;");
}

/**
 * Strip characters XML 1.0 forbids outright.
 *
 * Not the same problem as escaping. Control characters below 0x20 — other than tab,
 * newline and carriage return — have NO valid representation in XML 1.0, not even
 * as a numeric reference. A single stray 0x0C in a database-authored excerpt makes
 * the entire feed unparseable, and every reader that subscribes to it silently
 * drops the blog.
 */
export function stripInvalidXmlChars(value: string): string {
  return value.replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f]/g, "");
}

/** Escape and sanitise in the order that leaves valid XML. */
function text(value: string): string {
  return escapeXml(stripInvalidXmlChars(value));
}

/**
 * Format a timestamp as RFC 822, which RSS 2.0 requires.
 *
 * Not ISO 8601. RSS predates it, the spec names RFC 822, and readers that parse
 * strictly reject an ISO date — which shows up as items with no date, sorted
 * arbitrarily, rather than as an error anyone sees.
 *
 * `toUTCString()` produces exactly this format ("Sun, 02 Aug 2026 00:00:00 GMT").
 */
export function toRfc822(iso: string): string {
  const date = new Date(iso);
  // An unparseable date yields "Invalid Date", which would be worse in the feed
  // than an absent one. The caller filters items this returns "" for.
  return Number.isNaN(date.getTime()) ? "" : date.toUTCString();
}

/** Serialise a feed to RSS 2.0. */
export function renderRssFeed(options: FeedOptions): string {
  const items = options.items
    .map((item) => {
      const published = toRfc822(item.published);

      return [
        "    <item>",
        `      <title>${text(item.title)}</title>`,
        `      <link>${text(item.link)}</link>`,
        // The item's permanent identifier. isPermaLink="true" says the guid IS a
        // URL that resolves — which it is. Readers use this, not the link, to
        // decide whether an item has been seen before.
        `      <guid isPermaLink="true">${text(item.link)}</guid>`,
        `      <description>${text(item.description)}</description>`,
        published ? `      <pubDate>${published}</pubDate>` : "",
        ...(item.categories ?? []).map(
          (category) => `      <category>${text(category)}</category>`,
        ),
        "    </item>",
      ]
        .filter(Boolean)
        .join("\n");
    })
    .join("\n");

  // lastBuildDate is the newest item's date, not the current time. Using `now`
  // would change the document on every request, so every conditional GET would
  // miss and the feed could never be cached — and it would claim the blog was
  // updated each time a reader polled it.
  const lastBuild = options.items
    .map((item) => toRfc822(item.published))
    .filter(Boolean)[0];

  return `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom">
  <channel>
    <title>${text(options.title)}</title>
    <link>${text(options.siteUrl)}</link>
    <description>${text(options.description)}</description>
    <language>${text(options.language ?? "en")}</language>
${lastBuild ? `    <lastBuildDate>${lastBuild}</lastBuildDate>\n` : ""}\
    <atom:link href="${text(options.feedUrl)}" rel="self" type="application/rss+xml" />
${items}
  </channel>
</rss>
`;
}
