"use client";

import * as React from "react";

import { cn } from "@/lib/utils";

import { getResource } from "./resources";
import { ResourceScreen } from "./resource-screen";

/**
 * Several resources under one route.
 *
 * The taxonomy screen holds categories and tags; the profile screen holds nine
 * sub-resources. Giving each its own nav entry would produce a sidebar of eleven
 * links to things that are edited together in one sitting — so they share a route
 * and a tab strip.
 */
export function TabbedScreen({
  resourceKeys,
  heading,
  description,
}: {
  resourceKeys: readonly string[];
  heading: string;
  description?: string;
}) {
  const tabs = React.useMemo(
    () => resourceKeys.map((key) => getResource(key)),
    [resourceKeys],
  );
  const [active, setActive] = React.useState(0);

  const tabRefs = React.useRef<(HTMLButtonElement | null)[]>([]);

  /*
   Arrow-key navigation, which is what makes this a tablist rather than a row of
   buttons that look like one.

   The ARIA pattern says a tablist is ONE tab stop: arrows move between tabs and
   Tab leaves for the panel. Without this, a keyboard user tabs through nine tabs
   to reach the content — the same problem the sidebar's skip link exists for.
  */
  function onKeyDown(event: React.KeyboardEvent) {
    const last = tabs.length - 1;
    let next: number | null = null;

    if (event.key === "ArrowRight") next = active === last ? 0 : active + 1;
    else if (event.key === "ArrowLeft") next = active === 0 ? last : active - 1;
    else if (event.key === "Home") next = 0;
    else if (event.key === "End") next = last;

    if (next === null) return;
    event.preventDefault();
    setActive(next);
    tabRefs.current[next]?.focus();
  }

  return (
    <div className="space-y-5">
      <header>
        <h1 className="text-xl font-semibold tracking-tight text-foreground">{heading}</h1>
        {description ? (
          <p className="mt-1 text-sm text-muted-foreground">{description}</p>
        ) : null}
      </header>

      <div
        role="tablist"
        aria-label={heading}
        onKeyDown={onKeyDown}
        className="flex flex-wrap gap-1 border-b border-border pb-2"
      >
        {tabs.map((resource, index) => (
          <button
            key={resource.key}
            ref={(node) => {
              tabRefs.current[index] = node;
            }}
            type="button"
            role="tab"
            id={`tab-${resource.key}`}
            aria-selected={index === active}
            aria-controls={`panel-${resource.key}`}
            // Only the active tab is in the tab order — the arrow keys handle the
            // rest. This is the "roving tabindex" the ARIA pattern requires.
            tabIndex={index === active ? 0 : -1}
            onClick={() => setActive(index)}
            className={cn(
              "rounded-md px-3 py-1.5 text-sm transition-colors",
              "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              index === active
                ? "bg-accent font-medium text-foreground"
                : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
            )}
          >
            {resource.plural}
          </button>
        ))}
      </div>

      {tabs.map((resource, index) => (
        <div
          key={resource.key}
          role="tabpanel"
          id={`panel-${resource.key}`}
          aria-labelledby={`tab-${resource.key}`}
          hidden={index !== active}
          tabIndex={0}
        >
          {/*
            Mounted only when active. Nine resource tables all fetching on load
            would be nine requests for eight screens nobody is looking at.
          */}
          {index === active ? <ResourceScreen resourceKey={resource.key} /> : null}
        </div>
      ))}
    </div>
  );
}
