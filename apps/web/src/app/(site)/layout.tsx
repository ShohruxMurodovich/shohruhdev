import { Suspense } from "react";
import { cacheLife } from "next/cache";
import { Header } from "@/components/layout/header";
import { Footer } from "@/components/layout/footer";
import { getProfile } from "@/lib/api/queries";
import { SETTINGS } from "@/lib/settings";

/**
 * The public site's shell.
 *
 * A route group `(site)` rather than a path segment, so the header and footer wrap
 * every public page without adding `/site` to any URL. The admin group in Phase 6
 * gets its own shell the same way.
 */
export default function SiteLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <Header />
      {/*
        `id="main"` is the skip link's target — the link itself is the first
        focusable element in the root layout. tabIndex={-1} makes the element
        programmatically focusable so the browser actually moves focus here rather
        than only scrolling, which is what makes the skip link do anything for a
        screen-reader user.
      */}
      <main id="main" tabIndex={-1} className="flex-1 outline-none">
        {children}
      </main>
      {/*
        The footer needs the social links, which come from the API. Wrapped in
        Suspense with a reserved-height fallback so a slow profile fetch cannot delay
        the page content above it — and so the layout does not shift when it arrives.
      */}
      <Suspense
        fallback={<div className="mt-auto h-64 border-t border-border bg-surface" />}
      >
        <SiteFooter />
      </Suspense>
    </>
  );
}

/**
 * The footer's cache boundary.
 *
 * `use cache` here rather than only relying on getProfile being cached, because this
 * component also reads the current year — and under Cache Components, calling
 * `new Date()` outside a cached scope is a build error, since a prerendered page would
 * otherwise freeze the year the build ran in.
 *
 * `cacheLife('days')` bounds how stale the copyright year can get: at most a day, and
 * only ever on 1 January. A shorter lifetime would re-render the footer for no reason;
 * a longer one would show the wrong year for longer than is defensible.
 */
async function SiteFooter() {
  "use cache";
  cacheLife("days");

  const profile = await getProfile();

  return (
    <Footer
      socialLinks={profile.social_links}
      location={profile.settings[SETTINGS.contactLocation]}
      year={new Date().getFullYear()}
    />
  );
}
