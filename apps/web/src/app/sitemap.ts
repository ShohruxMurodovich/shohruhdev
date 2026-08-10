import type { MetadataRoute } from "next";
import { getPosts, getProjects } from "@/lib/api/queries";
import { toolSlugs } from "@/features/playground/registry";
import { siteUrl } from "@/lib/env";

/**
 * sitemap.xml.
 *
 * NO `new Date()` anywhere in this file, for two independent reasons.
 *
 * The semantic one: `lastModified: new Date()` claims every page changed the moment the
 * sitemap was generated. That is not information — it is noise, and crawlers learn to
 * ignore a lastmod that always says "just now". Every timestamp here comes from real
 * content: a project's own `updated_at`, and for the static pages the most recent
 * content change across the site.
 *
 * The mechanical one: under Cache Components, reading the current time before reading
 * uncached or request data aborts the render. That surfaced during the first build as
 * `Connection closed` — caught by a try/catch and reported, misleadingly, as "could not
 * load projects". The API was healthy the whole time.
 *
 * This is also why the trigger fix in migration 20260801090700 matters: `updated_at`
 * had to stop advancing on page views, or every crawl would be told the content changed.
 */
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  let projects: Awaited<ReturnType<typeof getProjects>>["items"] = [];
  let posts: Awaited<ReturnType<typeof getPosts>>["items"] = [];
  let projectTotal = 0;
  let postTotal = 0;

  try {
    /**
     * perPage is the API's hard ceiling. If either collection ever exceeds it this
     * needs to paginate — and a silently truncated sitemap is precisely the failure
     * nobody notices, so the counts are checked below rather than trusted.
     *
     * The two run concurrently: they are independent reads, and awaiting them in
     * sequence would make the sitemap take as long as both.
     */
    const [projectPage, postPage] = await Promise.all([
      getProjects({ page: 1, perPage: 100 }),
      getPosts({ page: 1, perPage: 100 }),
    ]);
    projects = projectPage.items;
    projectTotal = projectPage.total;
    posts = postPage.items;
    postTotal = postPage.total;
  } catch (error) {
    /**
     * A sitemap that cannot build must not fail the build.
     *
     * The static routes are still emitted, so the site stays crawlable. Throwing would
     * let an API hiccup during a deploy break the whole deployment over a file that
     * crawlers re-read on their own schedule.
     */
    console.error("sitemap: could not load content, emitting static routes only", error);
  }

  if (projectTotal > projects.length) {
    console.warn(
      `sitemap: ${projectTotal} projects exist but only ${projects.length} were included — add pagination`,
    );
  }
  if (postTotal > posts.length) {
    console.warn(
      `sitemap: ${postTotal} posts exist but only ${posts.length} were included — add pagination`,
    );
  }

  /**
   * The newest content change across the site, used as `lastModified` for the pages
   * whose content is assembled from that data. Undefined when nothing loaded, and the
   * field is then omitted — an absent lastmod is honest, a fabricated one is not.
   */
  const latestChange = newestUpdate([...projects, ...posts]);

  const staticRoutes: MetadataRoute.Sitemap = [
    { url: siteUrl, changeFrequency: "weekly", priority: 1, lastModified: latestChange },
    {
      url: `${siteUrl}/projects`,
      changeFrequency: "weekly",
      priority: 0.9,
      lastModified: latestChange,
    },
    {
      url: `${siteUrl}/about`,
      changeFrequency: "monthly",
      priority: 0.8,
      lastModified: latestChange,
    },
    {
      url: `${siteUrl}/resume`,
      changeFrequency: "monthly",
      priority: 0.8,
      lastModified: latestChange,
    },
    {
      url: `${siteUrl}/blog`,
      changeFrequency: "weekly",
      priority: 0.9,
      // The newest POST, not the newest content overall: a project edit does not
      // change the blog index, and telling a crawler otherwise wastes its budget.
      lastModified: newestUpdate(posts),
    },
    {
      url: `${siteUrl}/playground`,
      changeFrequency: "monthly",
      priority: 0.7,
    },
    {
      url: `${siteUrl}/terminal`,
      changeFrequency: "monthly",
      priority: 0.6,
    },
    {
      // Daily, because its content is read live from GitHub rather than from our own
      // database — it genuinely does change without a deploy.
      url: `${siteUrl}/opensource`,
      changeFrequency: "daily",
      priority: 0.6,
    },
    {
      // No lastModified: the contact page is a form, and its content does not change
      // with the portfolio.
      url: `${siteUrl}/contact`,
      changeFrequency: "yearly",
      priority: 0.5,
    },
  ];

  const projectRoutes: MetadataRoute.Sitemap = projects.map((project) => ({
    url: `${siteUrl}/projects/${project.slug}`,
    lastModified: new Date(project.updated_at),
    changeFrequency: "monthly" as const,
    priority: project.featured ? 0.9 : 0.7,
  }));

  const postRoutes: MetadataRoute.Sitemap = posts.map((post) => ({
    url: `${siteUrl}/blog/${post.slug}`,
    lastModified: new Date(post.updated_at),
    // Yearly, not monthly. An article is written once and corrected occasionally;
    // claiming monthly change on writing that has not changed is the same noise as
    // a fabricated lastmod, just expressed differently.
    changeFrequency: "yearly" as const,
    priority: post.featured ? 0.8 : 0.7,
  }));

  /**
   * The playground tools.
   *
   * No lastModified: these change when their code changes, which the registry
   * does not record, and inventing a date would be the fabricated lastmod this
   * file exists to avoid. Each is a real page with its own title and description
   * rather than a tab on one route, which is why they are worth listing at all.
   */
  const toolRoutes: MetadataRoute.Sitemap = toolSlugs.map((slug) => ({
    url: `${siteUrl}/playground/${slug}`,
    changeFrequency: "yearly" as const,
    priority: 0.6,
  }));

  return [...staticRoutes, ...projectRoutes, ...postRoutes, ...toolRoutes];
}

/** The most recent `updated_at` across the set, or undefined when the set is empty. */
function newestUpdate(entries: { updated_at: string }[]): Date | undefined {
  let newest: number | undefined;

  for (const entry of entries) {
    const time = new Date(entry.updated_at).getTime();
    // Guards against an unparseable timestamp producing an Invalid Date, which
    // serialises as an empty <lastmod> element and makes the sitemap invalid XML.
    if (!Number.isFinite(time)) continue;
    if (newest === undefined || time > newest) newest = time;
  }

  return newest === undefined ? undefined : new Date(newest);
}
