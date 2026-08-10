"use client";

import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/**
 * A toggle chip for a filter bar.
 *
 * Extracted when the blog filters needed the same control as the projects
 * filters. Two copies of a component whose entire value is its accessibility
 * behaviour is how one of them ends up missing `aria-pressed` after a redesign.
 *
 * `aria-pressed` rather than a checkbox: these are toggle buttons that navigate,
 * not form inputs that submit. It is what tells a screen reader the state — and
 * the visual treatment changes the BORDER as well as the colour, so the state is
 * not conveyed by colour alone (WCAG 1.4.1).
 *
 * `h-8` is 32px, comfortably over the 24px WCAG 2.5.8 minimum, and the gap
 * between chips is real spacing rather than margin collapsed into the target.
 */
export function FilterChip({
  active,
  onClick,
  children,
}: {
  active: boolean;
  onClick: () => void;
  children: ReactNode;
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
