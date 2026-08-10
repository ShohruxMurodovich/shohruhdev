import Link from "next/link";
import { Container } from "@/components/ui";
import { SocialLinks } from "@/components/layout/social-links";
import type { SocialLink } from "@/lib/schemas";

/**
 * The site footer. A Server Component — nothing here is interactive.
 *
 * `year` is a PROP, not `new Date().getFullYear()` computed here.
 *
 * Under Cache Components, reading the current time in a Server Component that has not
 * first read uncached or request data is a build error
 * (`next-prerender-current-time`) — and correctly so: a prerendered page would freeze
 * whatever year the build ran in. The caller reads it inside a `use cache` scope, so
 * the value is part of a cache entry with a known lifetime and refreshes with it.
 *
 * The alternative — rendering the year client-side — would ship JavaScript to print
 * four digits.
 */
export function Footer({
  socialLinks,
  location,
  year,
}: {
  socialLinks: SocialLink[];
  location?: string;
  year: number;
}) {
  return (
    <footer className="mt-auto border-t border-border bg-surface">
      <Container>
        <div className="flex flex-col gap-8 py-12">
          <div className="flex flex-col gap-6 sm:flex-row sm:items-start sm:justify-between">
            <div className="flex flex-col gap-2">
              <p className="text-sm font-semibold text-foreground">Shohrux Abdullaev</p>
              <p className="max-w-xs text-sm leading-relaxed text-muted-foreground">
                Full-stack engineer building FinTech, EdTech and enterprise systems.
                {location ? ` Based in ${location}.` : ""}
              </p>
            </div>

            <nav aria-label="Footer" className="flex flex-col gap-2">
              <p className="text-xs font-semibold uppercase tracking-wider text-subtle-foreground">
                Site
              </p>
              <ul className="flex flex-col text-sm">
                {/*
                  `as const` keeps each href a literal type rather than widening to
                  string, which is what lets typedRoutes check them. Without it the
                  array is string[] and every href becomes an unchecked cast.
                */}
                {(
                  [
                    { href: "/projects", label: "Projects" },
                    { href: "/blog", label: "Writing" },
                    { href: "/playground", label: "Playground" },
                    { href: "/terminal", label: "Terminal" },
                    { href: "/about", label: "About" },
                    { href: "/opensource", label: "Open Source" },
                    { href: "/resume", label: "Résumé" },
                    { href: "/contact", label: "Contact" },
                  ] as const
                ).map((item) => (
                  <li key={item.href}>
                    <Link
                      href={item.href}
                      /*
                        `inline-flex min-h-6 py-1` rather than a bare inline link with
                        `gap` between rows.
                        A 14px line box is ~17px tall, which fails WCAG 2.5.8 Target
                        Size (Minimum, AA in WCAG 2.2) — and the spacing exception does
                        not rescue it either: with 6px between 17px-tall targets the
                        24px circles centred on each still intersect. Padding makes the
                        target itself 24px+, which is the unambiguous fix, and moving
                        the spacing INTO the link means the gap is clickable rather
                        than dead space between two small targets.
                      */
                      className="inline-flex min-h-6 items-center rounded py-1 text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      {item.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </nav>

            {socialLinks.length > 0 && (
              <div className="flex flex-col gap-2">
                <p className="text-xs font-semibold uppercase tracking-wider text-subtle-foreground">
                  Elsewhere
                </p>
                <SocialLinks links={socialLinks} variant="list" />
              </div>
            )}
          </div>

          <div className="flex flex-col gap-3 border-t border-border pt-6 text-xs text-subtle-foreground sm:flex-row sm:items-center sm:justify-between">
            <p>© {year} Shohrux Abdullaev. All rights reserved.</p>
            <p className="font-mono">Next.js 16 · React 19 · Go 1.25 · PostgreSQL 17</p>
          </div>
        </div>
      </Container>
    </footer>
  );
}
