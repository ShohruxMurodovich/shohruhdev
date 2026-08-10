"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Menu, X } from "lucide-react";
import { useScrolled } from "@/lib/hooks";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { ThemeToggle } from "@/components/layout/theme-toggle";

/**
 * The site header.
 *
 * A Client Component, and it has to be: it reads the pathname to mark the active
 * link, holds the mobile drawer's open state, and tracks scroll to intensify the
 * glass. Everything inside it is static markup, so the client cost is the component
 * itself rather than the content.
 */

type NavItem = { href: string; label: string };

/**
 * Routes that exist today. /blog and /playground are deliberately absent until
 * Phases 3 and 4 ship — a nav link to a 404 is worse than a missing link, and with
 * `typedRoutes` enabled an href to a non-existent route is a type error anyway.
 */
const navItems = [
  { href: "/projects", label: "Projects" },
  { href: "/blog", label: "Writing" },
  { href: "/playground", label: "Playground" },
  { href: "/terminal", label: "Terminal" },
  { href: "/about", label: "About" },
  { href: "/opensource", label: "Open Source" },
  { href: "/resume", label: "Résumé" },
  { href: "/contact", label: "Contact" },
] as const satisfies readonly NavItem[];

export function Header() {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);
  const closeButtonRef = useRef<HTMLButtonElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);

  /** Reads window.scrollY during render via useSyncExternalStore — see lib/hooks.ts. */
  const scrolled = useScrolled(8);

  /**
   * Close the drawer on navigation.
   *
   * Required under Cache Components, not merely tidy. Next preserves routes with React
   * `<Activity>` in hidden mode instead of unmounting them, so this component keeps its
   * state across navigation — a drawer left open would still be open when the visitor
   * navigated back, over the wrong page.
   *
   * Adjusted DURING RENDER rather than in an effect. This is React's documented
   * "adjusting state when a prop changes" pattern: setState in an effect would render
   * the open drawer once over the new page and then close it, which is a visible flash.
   * setState during render discards the in-progress render and retries immediately,
   * before anything is committed to the DOM.
   */
  const [renderedPathname, setRenderedPathname] = useState(pathname);
  if (pathname !== renderedPathname) {
    setRenderedPathname(pathname);
    setOpen(false);
  }

  /**
   * Lock the body and handle Escape while the drawer is open.
   *
   * The scroll lock matters on iOS, where a fixed overlay still lets the page behind
   * it scroll — the drawer appears to drift as the content moves underneath.
   */
  useEffect(() => {
    if (!open) return;

    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("keydown", onKeyDown);

    // Move focus into the drawer, so a keyboard user's next Tab is inside it rather
    // than continuing through the page behind.
    closeButtonRef.current?.focus();

    /**
     * Captured now, not read in the cleanup.
     *
     * A ref read inside a cleanup function sees whatever the ref points at when the
     * cleanup RUNS, which for an unmounting component is null — so the focus return
     * would silently do nothing. Copying the node into a local closes that.
     */
    const trigger = triggerRef.current;

    return () => {
      document.body.style.overflow = previousOverflow;
      document.removeEventListener("keydown", onKeyDown);
      // Return focus to the trigger. Without this, closing the drawer drops focus to
      // the top of the document and the visitor loses their place entirely.
      trigger?.focus();
    };
  }, [open]);

  return (
    <header
      className={cn(
        "sticky top-0 z-50 w-full",
        // Glass, applied via the .glass utility so the backdrop-filter fallback for
        // browsers without support lives in one place.
        "glass",
        "transition-[border-color,background-color] duration-200",
        scrolled ? "border-b border-border" : "border-b border-transparent",
      )}
    >
      <nav
        aria-label="Main"
        className="mx-auto flex h-16 w-full max-w-6xl items-center gap-4 px-5 sm:px-6 lg:px-8"
      >
        <Link
          href="/"
          className={cn(
            "group flex shrink-0 items-center gap-2 rounded-md text-sm font-semibold tracking-tight",
            "outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
          )}
          // aria-current for the home link too, so "you are here" is consistent
          // across every nav target rather than only the ones in the list.
          aria-current={pathname === "/" ? "page" : undefined}
        >
          <span
            aria-hidden
            className="grid size-7 place-items-center rounded-md bg-brand font-mono text-xs font-bold text-brand-foreground"
          >
            sa
          </span>
          <span className="text-foreground">shohruhdev</span>
          <span className="text-subtle-foreground">.uz</span>
        </Link>

        <div className="flex-1" />

        {/* Desktop navigation */}
        <ul className="hidden items-center gap-1 md:flex">
          {navItems.map((item) => {
            // startsWith so /projects/proctoring-uz still marks Projects active.
            // Exact match would leave the nav showing nothing selected on a detail
            // page, which reads as being lost.
            const active = pathname === item.href || pathname.startsWith(`${item.href}/`);
            return (
              <li key={item.href}>
                <Link
                  href={item.href}
                  aria-current={active ? "page" : undefined}
                  className={cn(
                    "relative rounded-md px-3 py-2 text-sm transition-colors",
                    "outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    active
                      ? "text-brand-fg"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                >
                  {item.label}
                  {active && (
                    // A visible underline in addition to the colour change. Colour
                    // alone would be the only indicator of the current page, which
                    // is a WCAG 1.4.1 failure.
                    <span
                      aria-hidden
                      className="absolute inset-x-3 -bottom-px h-0.5 rounded-full bg-brand-fg"
                    />
                  )}
                </Link>
              </li>
            );
          })}
        </ul>

        <div className="hidden md:block">
          <ThemeToggle />
        </div>

        {/* Mobile controls */}
        <div className="flex items-center gap-1 md:hidden">
          <ThemeToggle />
          <Button
            ref={triggerRef}
            variant="ghost"
            size="icon"
            aria-label={open ? "Close menu" : "Open menu"}
            aria-expanded={open}
            aria-controls="mobile-nav"
            onClick={() => setOpen((value) => !value)}
          >
            {open ? <X aria-hidden /> : <Menu aria-hidden />}
          </Button>
        </div>
      </nav>

      {/* Mobile drawer */}
      <div
        id="mobile-nav"
        // `hidden` rather than conditional rendering, so aria-controls always points
        // at an element that exists. An aria-controls target that appears and
        // disappears is announced inconsistently across screen readers.
        hidden={!open}
        className="border-t border-border bg-surface md:hidden"
      >
        <ul className="mx-auto flex max-w-6xl flex-col gap-1 px-5 py-3 sm:px-6">
          {navItems.map((item) => {
            const active = pathname === item.href || pathname.startsWith(`${item.href}/`);
            return (
              <li key={item.href}>
                <Link
                  href={item.href}
                  aria-current={active ? "page" : undefined}
                  className={cn(
                    // min-h-11 — a 44px touch target, WCAG 2.5.8.
                    "flex min-h-11 items-center rounded-lg px-3 text-base transition-colors",
                    "outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    active
                      ? "bg-brand-subtle text-brand-fg"
                      : "text-muted-foreground hover:bg-accent hover:text-foreground",
                  )}
                >
                  {item.label}
                </Link>
              </li>
            );
          })}
        </ul>
      </div>

      {/*
        The close button lives inside the drawer for focus order but is visually the
        header's X. Rendered last so the focus-return effect can reach it by ref.
      */}
      <button
        ref={closeButtonRef}
        type="button"
        hidden={!open}
        onClick={() => setOpen(false)}
        className="sr-only"
      >
        Close menu
      </button>
    </header>
  );
}
