import type { MetadataRoute } from "next";
import { siteUrl } from "@/lib/env";

/**
 * robots.txt.
 *
 * The disallow list is the part that matters. `/admin` and `/api` are not secret — they
 * are protected by authentication — but there is no reason to spend a crawler's budget
 * on routes that will only ever return a redirect to a login page, and no reason to
 * have admin URLs turn up in a search index for someone to probe.
 *
 * robots.txt is a request, not a control. Anything that actually needs to be private is
 * behind auth; this file only shapes the behaviour of crawlers that choose to honour it.
 */
export default function robots(): MetadataRoute.Robots {
  return {
    rules: [
      {
        userAgent: "*",
        allow: "/",
        disallow: [
          "/admin",
          "/admin/",
          "/api/",
          // Next's internal asset routes. Crawling them wastes budget on files that
          // are already referenced from the pages that need them.
          "/_next/",
        ],
      },
    ],
    sitemap: `${siteUrl}/sitemap.xml`,
    host: siteUrl,
  };
}
