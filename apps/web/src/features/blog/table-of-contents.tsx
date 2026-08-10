"use client";

import { useEffect, useState } from "react";
import { cn } from "@/lib/utils";
import { usePrefersReducedMotion } from "@/lib/hooks";
import type { TocEntry } from "@/lib/content/toc";

/**
 * The article's table of contents, with the current section highlighted.
 *
 * IntersectionObserver rather than a scroll listener. A scroll handler fires on
 * every frame of a scroll and has to read `getBoundingClientRect()` for every
 * heading to answer the same question — which is layout thrashing on the main
 * thread during the one interaction where jank is most visible. The observer is
 * given the work once and reports only when the answer changes.
 *
 * The list renders server-side and every entry is a working anchor before any
 * JavaScript runs. The highlight is the only thing this component adds.
 */
export function TableOfContents({ toc }: { toc: TocEntry[] }) {
  const [activeId, setActiveId] = useState<string>("");
  const reducedMotion = usePrefersReducedMotion();

  useEffect(() => {
    if (toc.length === 0) return;

    const headings = toc
      .map((entry) => document.getElementById(entry.id))
      .filter((el): el is HTMLElement => el !== null);

    if (headings.length === 0) return;

    /**
     * A band near the top of the viewport, not the whole viewport.
     *
     * `-20% 0px -70% 0px` shrinks the observed region to the strip between 20%
     * and 30% down the screen, so "current section" means "the heading just
     * above the reading position". Observing the full viewport instead makes
     * every heading on a tall screen active at once, and the highlight jumps to
     * whichever one the callback happened to report last.
     */
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((entry) => entry.isIntersecting)
          .sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);

        if (visible.length > 0) {
          setActiveId(visible[0].target.id);
          return;
        }

        /**
         * Nothing in the band. This happens constantly — between two widely
         * spaced headings, and at the very top and bottom of the page — and
         * leaving the highlight where it was is correct: the reader is still
         * inside the last section that passed.
         */
      },
      { rootMargin: "-20% 0px -70% 0px", threshold: 0 },
    );

    for (const heading of headings) observer.observe(heading);
    return () => observer.disconnect();
  }, [toc]);

  if (toc.length < 2) {
    // A contents list with one entry is a link to the top of the article the
    // reader is already looking at.
    return null;
  }

  return (
    <nav aria-labelledby="toc-heading" className="flex flex-col gap-3">
      <h2
        id="toc-heading"
        className="text-xs font-semibold uppercase tracking-wider text-subtle-foreground"
      >
        On this page
      </h2>

      <ul className="flex flex-col gap-0.5 border-l border-border">
        {toc.map((entry) => {
          const active = entry.id === activeId;
          return (
            <li key={entry.id}>
              <a
                href={`#${entry.id}`}
                /*
                  aria-current="location" is the correct token for "this is the
                  section being viewed" — `page` would claim the link points at
                  the current page, which for an in-page anchor is misleading.
                */
                aria-current={active ? "location" : undefined}
                onClick={
                  reducedMotion
                    ? undefined
                    : (event) => {
                        /*
                          Smooth scrolling is opted INTO here rather than set
                          globally on <html>. Next 16 no longer overrides
                          scroll-behavior on navigation, so a global `smooth`
                          makes every route change slow-scroll instead of
                          jumping — and route changes are not what anyone wants
                          animated.
                        */
                        const target = document.getElementById(entry.id);
                        if (!target) return;
                        event.preventDefault();
                        target.scrollIntoView({ behavior: "smooth", block: "start" });
                        /*
                          scrollIntoView moves the viewport but not the focus, so
                          a keyboard user would carry on tabbing from the contents
                          list. Moving focus to the heading keeps the two in step.
                          tabIndex -1 makes a heading focusable without adding it
                          to the tab order.
                        */
                        target.setAttribute("tabindex", "-1");
                        target.focus({ preventScroll: true });
                        history.replaceState(null, "", `#${entry.id}`);
                      }
                }
                className={cn(
                  // min-h-6 clears the 24px WCAG 2.5.8 target minimum, which a
                  // bare 13px line box does not.
                  "-ml-px flex min-h-6 items-center border-l-2 py-1 pl-3 text-sm transition-colors dur-fast",
                  active
                    ? "border-brand-fg font-medium text-brand-fg"
                    : "border-transparent text-muted-foreground hover:border-border-strong hover:text-foreground",
                  entry.depth === 3 && "pl-6 text-xs",
                )}
              >
                {entry.text}
              </a>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
