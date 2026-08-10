"use client";

import { useCallback, useMemo, useTransition } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { X } from "lucide-react";
import { href } from "@/lib/routes";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import type { ProjectFilters as Filters } from "@/lib/schemas";

/**
 * The projects filter bar.
 *
 * The only Client Component on the projects page, and the smallest one that can do
 * the job. Filter state lives in the URL rather than in React state, which buys
 * three things a `useState` version cannot: a filtered view is shareable, the back
 * button steps through filter changes, and the server re-renders the list from the
 * same cached readers rather than the client re-fetching and re-sorting.
 */
export function ProjectFilters({ filters }: { filters: Filters }) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();

  /**
   * useTransition marks the navigation as non-urgent, so React keeps the current
   * list on screen while the server renders the filtered one. Without it, clicking a
   * filter blanks the grid until the response arrives — the page appears to reload.
   */
  const [pending, startTransition] = useTransition();

  const activeCategory = searchParams.get("category") ?? "";
  const activeTech = useMemo(() => new Set(searchParams.getAll("tech")), [searchParams]);
  const hasFilters = activeCategory !== "" || activeTech.size > 0;

  const navigate = useCallback(
    (params: URLSearchParams) => {
      // Page always resets on a filter change. Staying on page 3 of a result set
      // that now has one page shows an empty grid, which reads as "no results".
      params.delete("page");
      const query = params.toString();
      startTransition(() => {
        router.push(href(query ? `${pathname}?${query}` : pathname), {
          // Keep the visitor's place in the list rather than jumping to the top on
          // every chip click.
          scroll: false,
        });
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

  const toggleTech = (tech: string) => {
    const params = new URLSearchParams(searchParams);
    const current = params.getAll("tech");
    params.delete("tech");
    // Rebuild the repeated key from scratch: URLSearchParams has no "remove one
    // value of a repeated key" operation, and set() would collapse them all to one.
    for (const value of current) {
      if (value !== tech) params.append("tech", value);
    }
    if (!current.includes(tech)) params.append("tech", tech);
    navigate(params);
  };

  const clear = () => {
    const params = new URLSearchParams(searchParams);
    params.delete("category");
    params.delete("tech");
    navigate(params);
  };

  return (
    <div
      className={cn(
        "flex flex-col gap-4 transition-opacity",
        // A subtle dim while the server renders, so a click visibly registers even
        // when the response is fast.
        pending && "opacity-60",
      )}
    >
      {filters.categories.length > 0 && (
        <fieldset className="flex flex-col gap-2">
          {/*
            A real fieldset and legend. A row of buttons with no group label is
            announced as five unrelated controls; the legend makes it "Domain, group".
          */}
          <legend className="text-xs font-semibold uppercase tracking-wider text-subtle-foreground">
            Domain
          </legend>
          <div className="flex flex-wrap gap-2">
            {filters.categories.map((category) => {
              const active = activeCategory === category.slug;
              return (
                <FilterChip
                  key={category.slug}
                  active={active}
                  onClick={() => toggleCategory(category.slug)}
                >
                  {category.name}
                </FilterChip>
              );
            })}
          </div>
        </fieldset>
      )}

      {filters.tech.length > 0 && (
        <fieldset className="flex flex-col gap-2">
          <legend className="text-xs font-semibold uppercase tracking-wider text-subtle-foreground">
            Technology
          </legend>
          <div className="flex flex-wrap gap-2">
            {filters.tech.map((tech) => (
              <FilterChip
                key={tech}
                active={activeTech.has(tech)}
                onClick={() => toggleTech(tech)}
              >
                {tech}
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

/**
 * One filter chip.
 *
 * `aria-pressed` rather than a checkbox: these are toggle buttons that navigate, not
 * form inputs that submit. aria-pressed is what tells a screen reader the state, and
 * the visual treatment carries a border change as well as a colour change so the
 * state is not conveyed by colour alone.
 */
function FilterChip({
  active,
  onClick,
  children,
}: {
  active: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={active}
      className={cn(
        "inline-flex h-8 items-center rounded-full border px-3 text-xs font-medium",
        "transition-[background-color,border-color,color] duration-150",
        "outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
        active
          ? "border-brand-border bg-brand-subtle text-brand-fg"
          : "border-border-control text-muted-foreground hover:border-border-strong hover:text-foreground",
      )}
    >
      {children}
    </button>
  );
}
