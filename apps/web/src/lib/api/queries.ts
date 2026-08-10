import { cacheLife, cacheTag } from "next/cache";
import {
  apiGet,
  apiGetAllowDegraded,
  apiGetPage,
  type Degraded,
  type Page,
} from "@/lib/api/client";
import {
  githubActivitySchema,
  profileSchema,
  projectCardSchema,
  projectDetailSchema,
  projectFiltersSchema,
  settingsSchema,
  statsSchema,
  type GitHubActivity,
  type Profile,
  type ProjectCard,
  type ProjectDetail,
  type ProjectFilters,
  type Settings,
  type Stats,
} from "@/lib/schemas";
import { z } from "zod";

/**
 * Cached data readers.
 *
 * Every function here is a `use cache` boundary, which under Cache Components is
 * what makes a page prerenderable: the result becomes part of the static shell
 * instead of a request-time fetch. Without the directive, Next raises
 * `blocking-route` at build time rather than silently shipping a dynamic route —
 * which is the whole reason the flag is on.
 *
 * `cacheTag` groups entries for on-demand invalidation. The admin (Phase 6) calls
 * `revalidateTag('projects')` after a publish, and every reader tagged `projects`
 * refreshes without waiting for its lifetime to elapse.
 *
 * `cacheLife` is the fallback when nothing invalidates. Content the admin edits gets
 * a short profile because a stale portfolio is embarrassing; the GitHub heatmap gets
 * a long one because GitHub rate-limits by query cost and the data barely moves.
 */

export const tags = {
  projects: "projects",
  profile: "profile",
  settings: "settings",
  github: "github",
  stats: "stats",
} as const;

// ---------------------------------------------------------------------------
// projects
// ---------------------------------------------------------------------------

export type ProjectListParams = {
  page?: number;
  perPage?: number;
  sort?: string;
  category?: string;
  tech?: string[];
  featured?: boolean;
};

/**
 * A page of published projects.
 *
 * The arguments become part of the cache key automatically — different filters get
 * different entries, which is what makes a filterable list cacheable at all.
 */
export async function getProjects(
  params: ProjectListParams = {},
): Promise<Page<ProjectCard>> {
  "use cache";
  cacheTag(tags.projects);
  cacheLife("hours");

  return apiGetPage("/projects", projectCardSchema, {
    query: {
      page: params.page,
      per_page: params.perPage,
      sort: params.sort,
      category: params.category,
      // Sorted so two requests differing only in argument order hit the same cache
      // entry rather than creating two. The API sorts server-side as well, for the
      // same reason on its own Redis keys.
      tech: params.tech?.length ? [...params.tech].sort() : undefined,
      featured: params.featured,
    },
  });
}

/**
 * One project's case study.
 *
 * Throws ApiError with isNotFound for an unknown or unpublished slug; the page maps
 * that to notFound(). Draft projects are 404 rather than 403 — telling an anonymous
 * visitor that a slug exists but is unpublished leaks the content pipeline.
 */
export async function getProject(slug: string): Promise<ProjectDetail> {
  "use cache";
  cacheTag(tags.projects, `project:${slug}`);
  cacheLife("hours");

  return apiGet(`/projects/${encodeURIComponent(slug)}`, projectDetailSchema);
}

/** Featured projects for the landing page. */
export async function getFeaturedProjects(limit = 4): Promise<ProjectCard[]> {
  "use cache";
  cacheTag(tags.projects);
  cacheLife("hours");

  return apiGet("/projects/featured", z.array(projectCardSchema), {
    query: { limit },
  });
}

/**
 * Every published slug.
 *
 * Used by generateStaticParams and the sitemap. A dedicated endpoint rather than
 * paging the full list: the build needs one field per project, and fetching complete
 * case studies to extract a slug each would make the build slower for no reason.
 */
export async function getProjectSlugs(): Promise<string[]> {
  "use cache";
  cacheTag(tags.projects);
  cacheLife("hours");

  return apiGet("/projects/slugs", z.array(z.string()));
}

/** Categories and technologies present in published projects, for the filter bar. */
export async function getProjectFilters(): Promise<ProjectFilters> {
  "use cache";
  cacheTag(tags.projects);
  cacheLife("hours");

  return apiGet("/projects/filters", projectFiltersSchema);
}

// ---------------------------------------------------------------------------
// profile
// ---------------------------------------------------------------------------

/** The full public profile: skills, employment, education, contact channels. */
export async function getProfile(): Promise<Profile> {
  "use cache";
  cacheTag(tags.profile);
  cacheLife("hours");

  return apiGet("/profile", profileSchema);
}

/**
 * The landing page's counter row.
 *
 * A shorter lifetime than the profile it derives from, because the project count
 * moves whenever a project is published while the employment history does not.
 */
export async function getStats(): Promise<Stats> {
  "use cache";
  cacheTag(tags.stats, tags.projects);
  cacheLife("minutes");

  return apiGet("/stats", statsSchema);
}

/** Public site settings — hero copy, contact details, feature flags. */
export async function getSettings(): Promise<Settings> {
  "use cache";
  cacheTag(tags.settings);
  cacheLife("hours");

  return apiGet("/settings", settingsSchema);
}

// ---------------------------------------------------------------------------
// github
// ---------------------------------------------------------------------------

/**
 * GitHub activity: contribution heatmap, repositories, language breakdown.
 *
 * Returns a Degraded marker rather than throwing when no token is configured or
 * GitHub is unreachable. The caller renders a skeleton and an explanatory line; the
 * rest of the page is unaffected. Making this throw would put an error boundary over
 * a page whose other content is perfectly fine.
 *
 * `days` rather than `hours`: the API already caches for six hours behind its own
 * stale-copy fallback, and GitHub's GraphQL API bills by query cost rather than
 * request count — the calendar query is one of the expensive ones.
 */
export async function getGitHubActivity(): Promise<GitHubActivity | Degraded> {
  "use cache";
  cacheTag(tags.github);
  cacheLife("days");

  return apiGetAllowDegraded("/github/activity", githubActivitySchema);
}
