"use client";

import { useCallback, useMemo, useTransition } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { X } from "lucide-react";
import { href } from "@/lib/routes";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { FilterChip } from "@/components/ui/filter-chip";
import type { BlogFilters } from "@/lib/schemas";

/**
 * The blog filter bar.
 *
 * The only Client Component on the blog index. Filter state lives in the URL, not
 * in React state, which buys three things a `useState` version cannot: a filtered
 * view is shareable, the back button steps through filter changes, and the server
 * re-renders the list from the same cached readers rather than the client
 * re-fetching and re-sorting.
 *
 * Tags combine as an INTERSECTION, matching the API: selecting Go and PostgreSQL
 * narrows to posts carrying both. The count on each chip is the post count for
 * that tag alone, which is why a two-tag selection can legitimately show fewer
 * results than either number suggests.
 */
export function PostFilters({ filters }: { filters: BlogFilters }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();

  // Marks the navigation non-urgent, so React keeps the current list on screen
  // while the server renders the filtered one. Without it, clicking a filter
  // blanks the list until the response arrives and the page appears to reload.
  const [pending, startTransition] = useTransition();

  const activeCategory = searchParams.get("category") ?? "";
  const activeTags = useMemo(() => new Set(searchParams.getAll("tag")), [searchParams]);
  const hasFilters = activeCategory !== "" || activeTags.size > 0;

  const navigate = useCallback(
    (params: URLSearchParams) => {
      // Page always resets on a filter change. Staying on page 3 of a result set
      // that now has one page shows an empty list, which reads as "no results".
      params.delete("page");
      const query = params.toString();
      startTransition(() => {
        router.push(href(query ? `${pathname}?${query}` : pathname), { scroll: false });
      });
    },
    [pathname, router],
  );

  const toggleCategory = (slug: string) => {
    const params = new URLSearchParams(searchParams);
    if (activeCategory === slug) params.delete("category");
    else params.set("category", slug);
    navigate(params);
  };

  const toggleTag = (slug: string) => {
    const params = new URLSearchParams(searchParams);
    const current = params.getAll("tag");
    params.delete("tag");
    // Rebuilt from scratch: URLSearchParams has no "remove one value of a
    // repeated key", and set() would collapse every value to one.
    for (const value of current) {
      if (value !== slug) params.append("tag", value);
    }
    if (!current.includes(slug)) params.append("tag", slug);
    navigate(params);
  };

  const clear = () => {
    const params = new URLSearchParams(searchParams);
    params.delete("category");
    params.delete("tag");
    navigate(params);
  };

  if (filters.categories.length === 0 && filters.tags.length === 0) return null;

  return (
    <div
      className={cn("flex flex-col gap-4 transition-opacity", pending && "opacity-60")}
    >
      {filters.categories.length > 0 && (
        <fieldset className="flex flex-col gap-2">
          {/*
            A real fieldset and legend. A row of buttons with no group label is
            announced as N unrelated controls; the legend makes it "Topic, group".
          */}
          <legend className="text-xs font-semibold uppercase tracking-wider text-subtle-foreground">
            Topic
          </legend>
          <div className="flex flex-wrap gap-2">
            {filters.categories.map((category) => (
              <FilterChip
                key={category.slug}
                active={activeCategory === category.slug}
                onClick={() => toggleCategory(category.slug)}
              >
                {category.name}
              </FilterChip>
            ))}
          </div>
        </fieldset>
      )}

      {filters.tags.length > 0 && (
        <fieldset className="flex flex-col gap-2">
          <legend className="text-xs font-semibold uppercase tracking-wider text-subtle-foreground">
            Tag
          </legend>
          <div className="flex flex-wrap gap-2">
            {filters.tags.map((tag) => (
              <FilterChip
                key={tag.slug}
                active={activeTags.has(tag.slug)}
                onClick={() => toggleTag(tag.slug)}
              >
                {tag.name}
                {/*
                  The count is decoration, not information a screen reader needs
                  read as part of the button's name — "Go 2" announced as a label
                  is confusing. aria-hidden keeps the accessible name as the tag.
                */}
                <span aria-hidden className="ml-1.5 text-subtle-foreground">
                  {tag.count}
                </span>
              </FilterChip>
            ))}
          </div>
        </fieldset>
      )}

      {hasFilters && (
        <div>
          <Button variant="ghost" size="sm" onClick={clear}>
            <X aria-hidden />
            Clear filters
          </Button>
        </div>
      )}
    </div>
  );
}
