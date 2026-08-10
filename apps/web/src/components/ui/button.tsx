import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

/**
 * Button.
 *
 * Not a Client Component. It has no state and no event handlers of its own — a
 * consumer that needs onClick imports it into a client file, and a consumer that
 * needs a link renders `asChild`-style by using the `linkStyles` export on an
 * `<a>`. Marking this `"use client"` would drag every page that renders a button
 * into the client bundle for nothing.
 *
 * Every variant's colour pairing is one of the ratios verified in
 * tests/contrast.test.ts. `bg-brand` is only ever used with `text-brand-foreground`
 * (near-white), because #006295 measures 6.60:1 against white ink and 3.00:1 as text
 * on the page background — it is a fill, never a text colour.
 */
const buttonVariants = cva(
  cn(
    "inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-lg",
    "text-sm font-medium",
    // Motion is opt-in per property rather than `transition-all`, which would also
    // animate layout properties and cost a frame on every hover.
    "transition-[background-color,border-color,color,box-shadow,transform] duration-150",
    // Focus ring on the token verified at 4.90:1 — well past the 3.0 floor SC 1.4.11
    // requires for a non-text indicator. focus-visible, not focus, so a mouse click
    // does not leave a ring behind.
    "outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
    // Pointer-events-none as well as opacity: a disabled button that still fires
    // click handlers is a real bug, not a styling detail.
    "disabled:pointer-events-none disabled:opacity-50",
    "[&_svg]:pointer-events-none [&_svg]:shrink-0",
  ),
  {
    variants: {
      variant: {
        /** The brand fill. Near-white ink on #006295 — 6.60:1. */
        primary:
          "bg-brand text-brand-foreground hover:bg-brand-hover active:bg-brand-active",
        /** Neutral surface with a functional border at 3.30:1. */
        secondary:
          "bg-card text-foreground border border-border-control hover:bg-card-hover",
        /** Text-only, for tertiary actions. */
        ghost: "text-foreground hover:bg-accent",
        /** Accent text — the brand's verified foreground role at 7.45:1 AAA. */
        link: "text-brand-fg underline-offset-4 hover:underline p-0 h-auto",
        /**
         * `--destructive` resolves to danger-FILL (#b12c2e), not danger-text
         * (#ea6a64). The distinction is load-bearing: #ea6a64 is a fine danger text
         * colour at 6.36:1 on the background, but ink on it measures 3.41:1 — below
         * AA for a button label. The fill shade gives 6.42:1.
         */
        destructive: "bg-destructive text-destructive-foreground hover:opacity-90",
      },
      size: {
        sm: "h-8 px-3 text-xs [&_svg]:size-3.5",
        /**
         * 40px. Below the 44px WCAG 2.5.8 AAA target, which is a deliberate trade
         * for desktop density — but the mobile navigation and any icon-only control
         * use `icon` or `lg` so touch targets are never under 44px where fingers
         * are the input.
         */
        md: "h-10 px-4 [&_svg]:size-4",
        lg: "h-12 px-6 text-base [&_svg]:size-5",
        /** Square, 44px — a genuine touch target for icon-only controls. */
        icon: "size-11 [&_svg]:size-5",
      },
    },
    defaultVariants: { variant: "secondary", size: "md" },
  },
);

export type ButtonProps = React.ComponentProps<"button"> &
  VariantProps<typeof buttonVariants>;

export function Button({
  className,
  variant,
  size,
  type = "button",
  ...props
}: ButtonProps) {
  return (
    <button
      // Explicitly defaulted. An un-typed <button> inside a <form> is `submit`,
      // which makes any decorative button submit the form.
      type={type}
      className={cn(buttonVariants({ variant, size }), className)}
      {...props}
    />
  );
}

/**
 * The same styles for an anchor or a Next `<Link>`.
 *
 * A separate export rather than a polymorphic `as` prop. Polymorphism here costs
 * generic-heavy types that degrade editor completion, to save one import.
 */
export function buttonClass(
  options: VariantProps<typeof buttonVariants> & { className?: string } = {},
) {
  const { className, ...variants } = options;
  return cn(buttonVariants(variants), className);
}
