"use client";

import * as React from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { ExternalLink, LoaderCircle, LogOut, Menu, X } from "lucide-react";

import { ThemeToggle } from "@/components/layout/theme-toggle";
import { Button, buttonClass } from "@/components/ui/button";
import { href } from "@/lib/routes";
import { cn } from "@/lib/utils";

import { adminFetch } from "./lib/api";
import { isActive, navSections, type NavItem } from "./nav";
import { useSession } from "./session-provider";

/**
 * The admin shell: sidebar, header, and the authentication gate around them.
 */
export function AdminShell({ children }: { children: React.ReactNode }) {
  // Not destructured yet: `account` exists only on the authenticated branch of
  // the union, and pulling it out before the checks below would be a type error
  // rather than a narrowing.
  const session = useSession();
  const pathname = usePathname();
  const [menuOpen, setMenuOpen] = React.useState(false);

  /*
   Close the mobile drawer on navigation.

   Adjusted DURING RENDER rather than in an effect. React's own guidance for
   "reset some state when a value changes" is exactly this shape: compare against
   the previous value, and set during render so the component re-renders
   immediately with the corrected state, before anything is painted.

   The effect version — useEffect(() => setMenuOpen(false), [pathname]) — paints
   the new page WITH the drawer still open, then paints it again closed. One
   visible flash of a menu covering the page it just navigated to.
  */
  const [lastPath, setLastPath] = React.useState(pathname);
  if (lastPath !== pathname) {
    setLastPath(pathname);
    setMenuOpen(false);
  }

  if (session.status === "loading") {
    return <ShellLoading />;
  }

  /*
   Anonymous inside the shell means the proxy let the request through — the
   refresh cookie existed — but the exchange failed. An expired or revoked
   session, most often.

   The proxy cannot detect that: it can see a cookie exists, not whether the
   token behind it is still good. So the shell handles it, rather than rendering
   an admin frame whose every panel is an error.
  */
  if (session.status === "anonymous") {
    return <SessionExpired />;
  }

  // Narrowed by the two returns above.
  const { account, signOut, can, hasRole } = session;

  const visible = (item: NavItem) => {
    if (item.role) return hasRole(item.role);
    if (item.permission) return can(item.permission);
    return true;
  };

  const sections = navSections
    .map((section) => ({ ...section, items: section.items.filter(visible) }))
    .filter((section) => section.items.length > 0);

  return (
    <div className="min-h-dvh bg-background">
      {/* Mobile drawer backdrop. */}
      {menuOpen ? (
        <button
          type="button"
          aria-label="Close navigation"
          onClick={() => setMenuOpen(false)}
          className="fixed inset-0 z-30 bg-background/80 backdrop-blur-sm lg:hidden"
        />
      ) : null}

      <aside
        id="admin-nav"
        className={cn(
          "fixed inset-y-0 left-0 z-40 w-64 border-r border-border bg-card",
          "flex flex-col transition-transform duration-200",
          // Desktop: always on screen, always reachable.
          "lg:visible lg:translate-x-0",
          /*
           Mobile, closed: `invisible`, not just translated away.

           A translated-off-screen element is still in the accessibility tree and
           still in the tab order. Driving this proved it — with the drawer shut
           at 375px, focus landed on "Projects" at x=-256, so a keyboard user on a
           phone tabbed through seven links they could not see before reaching the
           page.

           `visibility: hidden` is what fixes it: per spec it removes the element
           from the tree AND makes it unfocusable. aria-hidden would do neither —
           it hides from screen readers while leaving the element focusable, which
           is its own violation (focusing an aria-hidden element).

           It is also animatable here: `visibility` is a discrete property, and
           the browser holds the visible value for the duration of the transition
           when going the other way, so the drawer still slides rather than
           popping.
          */
          menuOpen ? "visible translate-x-0" : "invisible -translate-x-full",
        )}
      >
        <div className="flex h-14 items-center justify-between border-b border-border px-4">
          <Link
            href={href("/admin")}
            className="text-sm font-semibold tracking-tight text-foreground"
          >
            shohruhdev<span className="text-brand-fg">.uz</span>
          </Link>
          <button
            type="button"
            onClick={() => setMenuOpen(false)}
            aria-label="Close navigation"
            className="rounded-md p-2 text-muted-foreground hover:text-foreground lg:hidden"
          >
            <X className="size-4" aria-hidden="true" />
          </button>
        </div>

        <nav aria-label="Admin" className="flex-1 space-y-6 overflow-y-auto px-3 py-4">
          {sections.map((section) => (
            <div key={section.label}>
              <h2 className="px-3 pb-2 text-xs font-medium uppercase tracking-wider text-muted-foreground">
                {section.label}
              </h2>
              <ul className="space-y-0.5">
                {section.items.map((item) => (
                  <li key={item.href}>
                    <NavLink item={item} active={isActive(pathname, item.href)} />
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>

        <div className="border-t border-border p-3">
          <a
            href="/"
            target="_blank"
            rel="noreferrer"
            className={cn(
              "flex items-center gap-2 rounded-lg px-3 py-2 text-sm",
              "text-muted-foreground transition-colors hover:bg-accent hover:text-foreground",
            )}
          >
            <ExternalLink className="size-4" aria-hidden="true" />
            View the site
          </a>
        </div>
      </aside>

      <div className="lg:pl-64">
        <header className="sticky top-0 z-20 flex h-14 items-center gap-3 border-b border-border bg-background/80 px-4 backdrop-blur-md">
          <button
            type="button"
            onClick={() => setMenuOpen(true)}
            aria-label="Open navigation"
            aria-expanded={menuOpen}
            aria-controls="admin-nav"
            className="rounded-md p-2 text-muted-foreground hover:text-foreground lg:hidden"
          >
            <Menu className="size-5" aria-hidden="true" />
          </button>

          <div className="ml-auto flex items-center gap-2">
            <ThemeToggle />
            <div className="hidden text-right sm:block">
              <p className="text-sm font-medium leading-tight text-foreground">
                {account.name}
              </p>
              <p className="text-xs leading-tight text-muted-foreground">
                {account.roles.join(", ")}
              </p>
            </div>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() => void signOut()}
              // The label is on the button rather than only on the icon, because
              // an icon-only sign-out is the control people click by accident.
            >
              <LogOut aria-hidden="true" />
              <span className="sr-only sm:not-sr-only">Sign out</span>
            </Button>
          </div>
        </header>

        {/*
          `id="main"` is the ROOT layout's skip-link target. Every route group
          has to provide it, because the link lives in the root layout and is the
          first focusable element on every page in the application.

          The admin previously rendered its own second skip link. Two of them is
          worse than one badly-aimed one: a keyboard user tabs into "Skip to
          content", then into another "Skip to content", and has no way to know
          which goes where.

          tabIndex={-1} makes the element programmatically focusable, so the
          browser MOVES FOCUS here rather than only scrolling — without it the
          link scrolls the page and leaves focus in the header, so the next Tab
          goes back into the navigation the user just skipped.
        */}
        <main id="main" tabIndex={-1} className="px-4 py-6 outline-none lg:px-8">
          {children}
        </main>
      </div>
    </div>
  );
}

function NavLink({ item, active }: { item: NavItem; active: boolean }) {
  const Icon = item.icon;

  return (
    <Link
      href={href(item.href)}
      // aria-current is what tells a screen reader which page this is. The colour
      // change alone is a WCAG 1.4.1 failure — it conveys state by colour only.
      aria-current={active ? "page" : undefined}
      className={cn(
        "flex items-center gap-3 rounded-lg px-3 py-2 text-sm transition-colors",
        active
          ? "bg-accent font-medium text-foreground"
          : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
      )}
    >
      <Icon className="size-4 shrink-0" aria-hidden="true" />
      <span className="flex-1">{item.label}</span>
      {item.badge ? <NavBadge kind={item.badge} /> : null}
    </Link>
  );
}

/**
 * A live count beside a nav item.
 *
 * Reads the dashboard endpoint, which returns every counter in one query — so the
 * two badges cost one request between them rather than one each.
 */
function NavBadge({ kind }: { kind: NonNullable<NavItem["badge"]> }) {
  /*
   The SAME query key the dashboard uses, so the two share one request.

   Before react-query these were two independent effects, and every visit to the
   panel fetched /admin/dashboard twice — once for the page and once for the
   badges beside it.
  */
  const query = useQuery({
    queryKey: ["/admin/dashboard"],
    queryFn: () =>
      adminFetch<{ pending_comments: number; unread_messages: number }>("/admin/dashboard"),
  });

  // A badge is decoration. An editor without analytics:read gets a 403 here, and
  // that must not become an error state beside a link that works perfectly well.
  const count = query.data
    ? kind === "pendingComments"
      ? query.data.pending_comments
      : query.data.unread_messages
    : null;

  if (!count) return null;

  return (
    <span
      className={cn(
        "min-w-5 rounded-full bg-brand px-1.5 py-0.5",
        "text-center text-xs font-medium tabular-nums text-brand-foreground",
      )}
    >
      {count}
      {/* The number alone reads as "3" with no context in a screen reader. */}
      <span className="sr-only">
        {kind === "pendingComments" ? " comments awaiting moderation" : " unread messages"}
      </span>
    </span>
  );
}

function ShellLoading() {
  return (
    <div className="flex min-h-dvh items-center justify-center">
      <p className="flex items-center gap-2 text-sm text-muted-foreground">
        <LoaderCircle className="size-4 animate-spin" aria-hidden="true" />
        {/* aria-live so the wait is announced rather than being silence. */}
        <span aria-live="polite">Restoring your session…</span>
      </p>
    </div>
  );
}

function SessionExpired() {
  return (
    <div className="flex min-h-dvh items-center justify-center px-5">
      <div className="max-w-sm space-y-4 text-center">
        <h1 className="text-lg font-semibold text-foreground">Your session has ended</h1>
        <p className="text-sm text-muted-foreground">
          Sign in again to continue. This happens after a long gap, or if the session
          was signed out from another device.
        </p>
        <Link href={href("/admin/login")} className={buttonClass({ variant: "primary" })}>
          Sign in
        </Link>
      </div>
    </div>
  );
}
