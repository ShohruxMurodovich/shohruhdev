import { cacheLife, cacheTag } from "next/cache";
import {
  apiGet,
  apiGetAllowDegraded,
  apiGetPage,
  ApiError,
  type Degraded,
  type Page,
} from "@/lib/api/client";
import {
  blogFiltersSchema,
  commentThreadSchema,
  githubActivitySchema,
  postCardSchema,
  postDetailSchema,
  profileSchema,
  projectCardSchema,
  projectDetailSchema,
  projectFiltersSchema,
  settingsSchema,
  statsSchema,
  type BlogFilters,
  type CommentThread,
  type GitHubActivity,
  type PostCard,
  type PostDetail,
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
  posts: "posts",
  comments: "comments",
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
 * One project's case study, or null when the slug does not resolve.
 *
 * ── WHY THIS RETURNS null RATHER THAN THROWING ──
 *
 * It used to throw, and the page caught `error instanceof ApiError && isNotFound`
 * to call notFound(). That check silently stopped working: an error thrown inside a
 * `use cache` scope is SERIALISED by Next before it reaches the caller, so what
 * arrives is a plain Error carrying a `digest` — the ApiError prototype is gone and
 * `instanceof` is false. The catch fell through to `throw error` and every unknown
 * slug answered 500 instead of 404.
 *
 * It was invisible for a whole phase because it only reproduces in a production
 * build, and because a 500 page and a 404 page both look like "not here" to a human
 * clicking a bad link. To a crawler they are opposites: a 404 de-indexes the URL, a
 * 500 makes it retry indefinitely.
 *
 * The `instanceof` check now happens INSIDE the cached function, where the error has
 * not crossed a boundary yet, and the not-found case is expressed in the return type
 * where no serialisation can lose it. Every other error still throws, which is
 * correct — an API outage is a 500.
 *
 * Draft projects are 404 rather than 403: telling an anonymous visitor that a slug
 * exists but is unpublished leaks the content pipeline.
 */
export async function getProject(slug: string): Promise<ProjectDetail | null> {
  "use cache";
  cacheTag(tags.projects, `project:${slug}`);
  cacheLife("hours");

  try {
    return await apiGet(`/projects/${encodeURIComponent(slug)}`, projectDetailSchema);
  } catch (error) {
    if (error instanceof ApiError && error.isNotFound) return null;
    throw error;
  }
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
// blog
// ---------------------------------------------------------------------------

export type PostListParams = {
  page?: number;
  perPage?: number;
  sort?: string;
  category?: string;
  tag?: string[];
  featured?: boolean;
};

/** A page of published posts. */
export async function getPosts(params: PostListParams = {}): Promise<Page<PostCard>> {
  "use cache";
  cacheTag(tags.posts);
  cacheLife("hours");

  return apiGetPage("/posts", postCardSchema, {
    query: {
      page: params.page,
      per_page: params.perPage,
      sort: params.sort,
      category: params.category,
      // Sorted so two requests differing only in argument order hit the same
      // entry. The API sorts server-side for the same reason on its Redis keys.
      tag: params.tag?.length ? [...params.tag].sort() : undefined,
      featured: params.featured,
    },
  });
}

/**
 * One article's metadata, or null when the slug does not resolve.
 *
 * Returns null rather than throwing for the same reason as getProject — an error
 * thrown inside a `use cache` scope is serialised and loses its prototype, so an
 * `instanceof ApiError` check at the call site silently fails and every unknown slug
 * becomes a 500. See the comment there.
 *
 * The BODY of a file-sourced post is deliberately not in this response — see
 * postDetailSchema. The page reads it from the filesystem instead.
 */
export async function getPost(slug: string): Promise<PostDetail | null> {
  "use cache";
  cacheTag(tags.posts, `post:${slug}`);
  cacheLife("hours");

  try {
    return await apiGet(`/posts/${encodeURIComponent(slug)}`, postDetailSchema);
  } catch (error) {
    if (error instanceof ApiError && error.isNotFound) return null;
    throw error;
  }
}

/** Every publicly visible slug, for generateStaticParams, the sitemap and RSS. */
export async function getPostSlugs(): Promise<string[]> {
  "use cache";
  cacheTag(tags.posts);
  cacheLife("hours");

  return apiGet("/posts/slugs", z.array(z.string()));
}

/** The most recent posts. */
export async function getLatestPosts(limit = 3): Promise<PostCard[]> {
  "use cache";
  cacheTag(tags.posts);
  cacheLife("hours");

  return apiGet("/posts/latest", z.array(postCardSchema), { query: { limit } });
}

/** Posts sharing tags with the given one. */
export async function getRelatedPosts(slug: string, limit = 3): Promise<PostCard[]> {
  "use cache";
  cacheTag(tags.posts, `post:${slug}`);
  cacheLife("hours");

  return apiGet(`/posts/${encodeURIComponent(slug)}/related`, z.array(postCardSchema), {
    query: { limit },
  });
}

/** Categories and tags in use, for the filter bar. */
export async function getBlogFilters(): Promise<BlogFilters> {
  "use cache";
  cacheTag(tags.posts);
  cacheLife("hours");

  return apiGet("/posts/filters", blogFiltersSchema);
}

/**
 * A post's approved comments.
 *
 * `minutes`, not `hours`, and its own tag. A comment approved in the admin panel
 * should appear on the article shortly afterwards, and tying it to the `posts` tag
 * would mean every approval invalidated every cached listing and article body to
 * publish one paragraph.
 */
export async function getComments(slug: string): Promise<CommentThread> {
  "use cache";
  cacheTag(tags.comments, `comments:${slug}`);
  cacheLife("minutes");

  return apiGet(`/posts/${encodeURIComponent(slug)}/comments`, commentThreadSchema);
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
