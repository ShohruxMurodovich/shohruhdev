import type { PostCard, Profile, ProjectCard, Stats } from "@/lib/schemas";

/**
 * The snapshot the terminal reads from.
 *
 * ── WHY A SNAPSHOT AND NOT FETCHES ──
 *
 * The obvious design is for each command to fetch what it needs. That produces a
 * terminal where `projects` takes 200 ms and shows a spinner, which is not what a
 * terminal is: a shell responds instantly or it is broken. It would also make every
 * command a network surface, in a Client Component, on a site whose playground page
 * makes a point of having none.
 *
 * So the page assembles one bundle server-side — from the SAME cached readers the
 * rest of the site uses — and hands it to the terminal as a prop. Commands are then
 * pure functions over data already in memory, which is why they can be tested
 * without a renderer, a server or a DOM.
 *
 * The cost is that the snapshot is as fresh as the page's cache entry. For a
 * terminal listing projects and posts, that is entirely fine.
 */
export type SiteContent = {
  profile: Profile;
  stats: Stats;
  projects: ProjectCard[];
  posts: PostCard[];
  /** From the playground registry — the fields a listing needs, nothing more. */
  tools: { slug: string; name: string; tagline: string }[];
  /**
   * The moment the page was rendered, as an ISO string.
   *
   * Passed in rather than read by the `date` command, for the same reason the
   * footer takes its year as a prop: reading the clock inside a component makes it
   * impure, and under Cache Components reading it in a Server Component that has
   * not first read request data is a build error.
   */
  builtAt: string;
};
