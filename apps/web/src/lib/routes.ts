import type { Route } from "next";

/**
 * Cast a runtime-built path to a typed route.
 *
 * `typedRoutes` types `<Link href>` as a union of the routes that exist, which catches
 * a typo in a literal href at compile time — the whole reason it is enabled. It cannot
 * check a string assembled at runtime, and `${pathname}?${query}` in the pagination and
 * filter controls is exactly that.
 *
 * One helper with one cast, rather than `as never` scattered at each call site. The
 * cast is safe here for a specific reason: every caller builds its path from
 * `usePathname()`, which by construction returns a route that exists, plus a query
 * string — and a query string cannot change which route a path resolves to.
 *
 * If a caller ever assembles a PATH rather than a query, this is the one place a
 * reviewer has to look.
 */
export function href(path: string): Route {
  return path as Route;
}
