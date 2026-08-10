"use client";

import { usePathname, useSearchParams } from "next/navigation";
import Link from "next/link";
import { ChevronLeft, ChevronRight } from "lucide-react";
import type { Route } from "next";
import { href } from "@/lib/routes";
import { cn } from "@/lib/utils";

/**
 * Pagination.
 *
 * Moved out of features/projects when the blog needed the same control. Two copies
 * of a pager is how one of them keeps `?page=1` in the canonical URL after a fix
 * lands in the other.
 *
 * Real `<Link>` elements, not buttons calling router.push. That means middle-click
 * opens a page in a new tab, the links are crawlable, and page 2 is a shareable URL —
 * none of which a button-driven pager gives you. It is a Client Component only
 * because it needs the current search params to build hrefs that preserve the active
 * filters.
 */
export function Pagination({
  page,
  totalPages,
  hasNext,
  hasPrev,
}: {
  page: number;
  totalPages: number;
  hasNext: boolean;
  hasPrev: boolean;
}) {
  const pathname = usePathname();
  const searchParams = useSearchParams();

  const hrefFor = (target: number) => {
    const params = new URLSearchParams(searchParams);
    // Page 1 drops the parameter entirely, so the canonical URL of the first page is
    // /blog rather than /blog ?page=1 — two URLs for one page is a duplicate
    // -content problem and splits any link equity between them.
    if (target <= 1) params.delete("page");
    else params.set("page", String(target));
    const query = params.toString();
    return href(query ? `${pathname}?${query}` : pathname);
  };

  const pages = pageWindow(page, totalPages);

  return (
    <nav aria-label="Pagination" className="flex items-center justify-center gap-1">
      <PagerLink href={hrefFor(page - 1)} disabled={!hasPrev} label="Previous page">
        <ChevronLeft aria-hidden className="size-4" />
        <span className="hidden sm:inline">Previous</span>
      </PagerLink>

      <ul className="flex items-center gap-1">
        {pages.map((entry, index) =>
          entry === "gap" ? (
            // Not a link, and not announced. An ellipsis read aloud between page
            // numbers is noise.
            <li
              key={`gap-${index}`}
              aria-hidden
              className="px-2 text-sm text-subtle-foreground"
            >
              …
            </li>
          ) : (
            <li key={entry}>
              <Link
                href={hrefFor(entry)}
                scroll={false}
                // aria-current="page" is what conveys the current page to a screen
                // reader; the background colour conveys it visually.
                aria-current={entry === page ? "page" : undefined}
                className={cn(
                  "grid h-9 min-w-9 place-items-center rounded-lg px-2 text-sm tabular-nums",
                  "outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring",
                  entry === page
                    ? "bg-brand text-brand-foreground font-semibold"
                    : "text-muted-foreground hover:bg-accent hover:text-foreground",
                )}
              >
                {entry}
              </Link>
            </li>
          ),
        )}
      </ul>

      <PagerLink href={hrefFor(page + 1)} disabled={!hasNext} label="Next page">
        <span className="hidden sm:inline">Next</span>
        <ChevronRight aria-hidden className="size-4" />
      </PagerLink>
    </nav>
  );
}

/**
 * A previous/next control.
 *
 * When disabled it renders a `<span>`, not a disabled `<a>`. An anchor without an
 * href is not focusable and not announced as a link, so a "disabled link" is neither
 * one thing nor the other; a span with aria-disabled is honest about being inert.
 */
function PagerLink({
  href,
  disabled,
  label,
  children,
}: {
  // Route, not ReturnType<typeof href>: the destructured parameter below is also
  // named `href`, so `typeof href` would resolve to the parameter and be circular.
  href: Route;
  disabled: boolean;
  label: string;
  children: React.ReactNode;
}) {
  const classes = cn(
    "inline-flex h-9 items-center gap-1 rounded-lg px-3 text-sm",
    "outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring",
  );

  if (disabled) {
    return (
      <span
        aria-disabled
        className={cn(classes, "cursor-not-allowed text-subtle-foreground opacity-50")}
      >
        {children}
      </span>
    );
  }

  return (
    <Link
      href={href}
      scroll={false}
      aria-label={label}
      className={cn(
        classes,
        "text-muted-foreground hover:bg-accent hover:text-foreground",
      )}
    >
      {children}
    </Link>
  );
}

/**
 * The page numbers to show: first, last, and a window around the current page.
 *
 * A pager that renders every page is fine at four pages and unusable at four hundred.
 * The window is fixed-width so the control does not change size as the visitor moves
 * through the set — a pager whose buttons shift position under the cursor is
 * genuinely annoying.
 */
function pageWindow(page: number, totalPages: number): (number | "gap")[] {
  const maxVisible = 7;

  if (totalPages <= maxVisible) {
    return Array.from({ length: totalPages }, (_, index) => index + 1);
  }

  const result: (number | "gap")[] = [1];

  const start = Math.max(2, page - 1);
  const end = Math.min(totalPages - 1, page + 1);

  // A gap of exactly one page is silly — "1 … 3" hides a single number behind an
  // ellipsis that takes the same space. Render the number instead.
  if (start > 2) result.push(start === 3 ? 2 : "gap");

  for (let current = start; current <= end; current++) result.push(current);

  if (end < totalPages - 1) {
    result.push(end === totalPages - 2 ? totalPages - 1 : "gap");
  }

  result.push(totalPages);
  return result;
}
