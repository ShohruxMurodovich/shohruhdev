import Link from "next/link";
import { ArrowRight, MapPin } from "lucide-react";
import { Container } from "@/components/ui";
import { buttonClass } from "@/components/ui/button";
import { SocialLinks } from "@/components/layout/social-links";
import { TypingWords } from "@/features/home/typing";
import { setting, settingList, SETTINGS } from "@/lib/settings";
import type { Profile } from "@/lib/schemas";

/**
 * The hero.
 *
 * A Server Component. The only client code it renders is TypingWords — a ~1 KB
 * island — so the headline, the buttons and the availability pill are all in the
 * static HTML and readable before any JavaScript loads.
 *
 * Every string comes from settings, so the copy is editable from the admin panel
 * without a deploy. The fallbacks are the seeded values, so a wiped settings table
 * degrades to correct copy rather than to blanks.
 */
export function Hero({ profile }: { profile: Profile }) {
  const { settings } = profile;

  const headline = setting(
    settings,
    SETTINGS.heroHeadline,
    "I build systems that hold up in production.",
  );
  const subhead = setting(settings, SETTINGS.heroSubhead);
  const availability = setting(settings, SETTINGS.heroAvailability);
  const location = setting(settings, SETTINGS.contactLocation);
  const words = settingList(settings, SETTINGS.heroTypingWords, ["Full-Stack Engineer"]);

  const primaryLinks = profile.social_links.filter((link) => link.primary);

  return (
    <section
      aria-labelledby="hero-heading"
      // `bg-aurora` is the animated gradient background. It uses layered radial
      // gradients rather than filter: blur() — blur on an animated element destroys
      // INP on mid-range Android, and the visual difference is negligible.
      className="bg-aurora relative"
    >
      <Container>
        <div className="flex flex-col gap-8 py-20 sm:py-28">
          {availability && (
            <p className="inline-flex w-fit items-center gap-2 rounded-full border border-brand-border bg-brand-subtle px-3 py-1.5 text-xs font-medium text-brand-fg">
              {/*
                A pulsing dot. Decorative, so aria-hidden — the text next to it
                already says what it means, and "green circle" adds nothing.
              */}
              <span aria-hidden className="relative flex size-1.5">
                <span className="absolute inline-flex size-full animate-ping rounded-full bg-success opacity-75" />
                <span className="relative inline-flex size-1.5 rounded-full bg-success" />
              </span>
              {availability}
            </p>
          )}

          <div className="flex flex-col gap-5">
            <h1
              id="hero-heading"
              className="max-w-3xl text-balance text-4xl font-semibold leading-[1.08] tracking-tight text-foreground sm:text-5xl lg:text-6xl"
            >
              {headline}
            </h1>

            {/*
              The typing line is a <p>, not part of the h1. Putting an animated,
              character-by-character element inside the page's only h1 would make the
              document's accessible name unstable — and the h1 is what a screen reader
              announces when the page loads.
            */}
            <p className="font-mono text-lg text-muted-foreground sm:text-xl">
              <span className="text-subtle-foreground">&gt; </span>
              <TypingWords words={words} />
            </p>

            {subhead && (
              <p className="max-w-2xl text-pretty text-base leading-relaxed text-muted-foreground sm:text-lg">
                {subhead}
              </p>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <Link
              href="/projects"
              className={buttonClass({ variant: "primary", size: "lg" })}
            >
              View projects
              <ArrowRight aria-hidden />
            </Link>
            <Link
              href="/contact"
              className={buttonClass({ variant: "secondary", size: "lg" })}
            >
              Get in touch
            </Link>
          </div>

          <div className="flex flex-wrap items-center gap-4 pt-2">
            {location && (
              <p className="inline-flex items-center gap-1.5 text-sm text-subtle-foreground">
                <MapPin aria-hidden className="size-3.5" />
                {location}
              </p>
            )}
            {primaryLinks.length > 0 && (
              <SocialLinks links={primaryLinks} variant="icons" />
            )}
          </div>
        </div>
      </Container>
    </section>
  );
}
