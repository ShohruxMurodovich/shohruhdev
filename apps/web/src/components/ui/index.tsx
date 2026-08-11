import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

/**
 * Layout and display primitives.
 *
 * All Server Components — none of them hold state. Collected in one file because
 * each is a handful of lines and a file per primitive would mean twelve imports to
 * build one page.
 */

// ---------------------------------------------------------------------------
// layout
// ---------------------------------------------------------------------------

/**
 * The horizontal container every section shares.
 *
 * `px-5` at the smallest size rather than `px-4`: 20px keeps text off the edge of a
 * 375px screen where 16px still reads as cramped, and the difference is visible.
 */
export function Container({
  className,
  children,
  size = "default",
}: {
  className?: string;
  children: React.ReactNode;
  size?: "default" | "narrow" | "wide";
}) {
  return (
    <div
      className={cn(
        "mx-auto w-full px-5 sm:px-6 lg:px-8",
        size === "narrow" && "max-w-3xl",
        size === "default" && "max-w-6xl",
        size === "wide" && "max-w-7xl",
        className,
      )}
    >
      {children}
    </div>
  );
}

/**
 * A vertical page section.
 *
 * Renders `<section>` with an optional `aria-labelledby` wired to its heading, so a
 * screen reader announces the landmark by name instead of "section".
 */
export function Section({
  className,
  children,
  id,
  labelledBy,
  spacing = "default",
}: {
  className?: string;
  children: React.ReactNode;
  id?: string;
  labelledBy?: string;
  spacing?: "default" | "tight" | "loose";
}) {
  return (
    <section
      id={id}
      aria-labelledby={labelledBy}
      /*
        Rhythm comes from the section-gap tokens, not from breakpoint jumps.

        The previous values (py-16 sm:py-24) changed once, at 640px, so vertical
        space was identical on a 700px-wide tablet and a 2560px display and then
        snapped between them. The tokens are clamp()-based, so the gap scales with
        the viewport continuously — which is what stops a page reading as cramped
        on a large screen and bloated on a small one.

        Defining it here rather than per section is the point: spacing set ad hoc
        in each component is why the old page had a different gap above "Tech
        stack" than above "Featured projects".
      */
      className={cn(
        spacing === "tight" && "section-rhythm-sm",
        spacing === "default" && "section-rhythm",
        spacing === "loose" && "section-rhythm-lg",
        className,
      )}
    >
      {children}
    </section>
  );
}

/**
 * A section's heading block: eyebrow, title, description.
 *
 * `id` is required when a caller passes `labelledBy` to the surrounding Section, and
 * the two must match — that pairing is what makes the landmark announceable.
 */
export function SectionHeading({
  eyebrow,
  title,
  description,
  id,
  align = "left",
  as: Heading = "h2",
}: {
  eyebrow?: string;
  title: React.ReactNode;
  description?: React.ReactNode;
  id?: string;
  align?: "left" | "center";
  as?: "h1" | "h2" | "h3";
}) {
  return (
    <div
      className={cn(
        "flex flex-col gap-3",
        align === "center" && "items-center text-center",
      )}
    >
      {eyebrow && (
        <p className="text-xs font-semibold uppercase tracking-[0.14em] text-brand-fg">
          {eyebrow}
        </p>
      )}
      <Heading
        id={id}
        className={cn(
          "text-balance font-semibold leading-tight tracking-tight text-foreground",
          Heading === "h1" ? "text-4xl sm:text-5xl" : "text-3xl",
        )}
      >
        {title}
      </Heading>
      {description && (
        <p className="max-w-2xl text-pretty text-base leading-relaxed text-muted-foreground">
          {description}
        </p>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// surfaces
// ---------------------------------------------------------------------------

/** A card surface. `interactive` adds hover affordances for a whole-card link. */
export function Card({
  className,
  children,
  interactive = false,
  as: Element = "div",
}: {
  className?: string;
  children: React.ReactNode;
  interactive?: boolean;
  as?: "div" | "article" | "li";
}) {
  return (
    <Element
      className={cn(
        "rounded-xl border border-border bg-card",
        interactive &&
          cn(
            "transition-[border-color,background-color,transform] duration-200",
            "hover:border-border-strong hover:bg-card-hover",
            // Lifts by 2px on hover. Suppressed under prefers-reduced-motion by the
            // global rule in base.css rather than per component.
            "hover:-translate-y-0.5",
            // The ring lands on the card when the link inside it is focused, so a
            // keyboard user sees the whole target rather than a sliver of text.
            "focus-within:border-brand-border focus-within:ring-2 focus-within:ring-ring",
          ),
        className,
      )}
    >
      {children}
    </Element>
  );
}

const badgeVariants = cva(
  "inline-flex items-center gap-1.5 rounded-md font-medium whitespace-nowrap",
  {
    variants: {
      variant: {
        /** Tinted brand surface with accent text. Both measured on card. */
        brand: "bg-brand-subtle text-brand-fg border border-brand-border",
        neutral: "bg-inset text-muted-foreground border border-border",
        outline: "text-muted-foreground border border-border-control",
        success: "bg-inset text-success border border-border",
        warning: "bg-inset text-warning border border-border",
        danger: "bg-inset text-danger border border-border",
      },
      size: {
        sm: "px-1.5 py-0.5 text-2xs",
        md: "px-2.5 py-1 text-xs",
      },
    },
    defaultVariants: { variant: "neutral", size: "md" },
  },
);

export type BadgeProps = React.ComponentProps<"span"> &
  VariantProps<typeof badgeVariants>;

export function Badge({ className, variant, size, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ variant, size }), className)} {...props} />;
}

/**
 * A horizontal rule with optional centred label.
 *
 * `aria-hidden` on the decorative variant: a screen reader announcing "separator"
 * between every section is noise, and the heading already conveys the boundary.
 */
export function Divider({ className }: { className?: string }) {
  return <hr aria-hidden className={cn("border-border", className)} />;
}

// ---------------------------------------------------------------------------
// loading
// ---------------------------------------------------------------------------

/**
 * A skeleton placeholder.
 *
 * `aria-hidden` and no text. The live region that announces "loading" belongs on the
 * container, once — a screen reader reading eight skeleton boxes is worse than
 * silence.
 */
export function Skeleton({
  className,
  style,
}: {
  className?: string;
  /**
   * Inline dimensions, for a placeholder that must reserve the real content's
   * height. Passed as `style` rather than a Tailwind class because the values are
   * per-instance numbers — generating `h-[520px]` utilities for each one would add a
   * class to the stylesheet for every distinct section height.
   */
  style?: React.CSSProperties;
}) {
  return (
    <div
      aria-hidden
      style={style}
      className={cn("animate-pulse rounded-md bg-muted", className)}
    />
  );
}

/**
 * A prose block for Markdown-derived copy.
 *
 * Deliberately not @tailwindcss/typography. That plugin styles by element selector
 * across a whole subtree, which fights the design tokens and pulls in defaults for
 * elements this content never contains. The rules here are in styles/base.css under
 * `.prose`, scoped to what the case studies actually use.
 */
export function Prose({
  className,
  children,
}: {
  className?: string;
  children: React.ReactNode;
}) {
  return <div className={cn("prose", className)}>{children}</div>;
}
