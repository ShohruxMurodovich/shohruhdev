import { Suspense } from "react";
import type { Metadata } from "next";
import { GitFork, Star } from "lucide-react";
import { GithubIcon } from "@/components/icons/brands";
import {
  Badge,
  Card,
  Container,
  Section,
  SectionHeading,
  Skeleton,
} from "@/components/ui";
import { buttonClass } from "@/components/ui/button";
import { Reveal } from "@/components/motion/reveal";
import { GitHubHeatmap } from "@/features/home/github-heatmap";
import { getGitHubActivity, getProfile } from "@/lib/api/queries";
import { isDegraded } from "@/lib/api/client";
import { formatNumber } from "@/lib/utils";
import { breadcrumbJsonLd, JsonLd } from "@/lib/seo/jsonld";
import type { GitHubActivity, Repository } from "@/lib/schemas";

export const metadata: Metadata = {
  title: "Open Source",
  description:
    "Public repositories, contribution activity and language breakdown, read live from the GitHub API.",
  alternates: { canonical: "/opensource" },
};

export default function OpenSourcePage() {
  return (
    <>
      <JsonLd
        data={breadcrumbJsonLd([
          { name: "Home", path: "/" },
          { name: "Open Source", path: "/opensource" },
        ])}
      />
      <Suspense fallback={<OpenSourceSkeleton />}>
        <OpenSourceContent />
      </Suspense>
    </>
  );
}

async function OpenSourceContent() {
  const [activity, profile] = await Promise.all([getGitHubActivity(), getProfile()]);

  const githubLink = profile.social_links.find((link) => link.platform === "github");
  const username = isDegraded(activity)
    ? (githubLink?.handle?.replace(/^@/, "") ?? "ShohruxMurodovich")
    : activity.username;

  return (
    <>
      <Section labelledBy="opensource-heading" spacing="tight">
        <Container>
          <SectionHeading
            id="opensource-heading"
            as="h1"
            eyebrow="Open source"
            title="Public work"
            description="Read from the GitHub API rather than copied into a database, so stars, languages and last-pushed dates are current instead of slowly rotting."
          />
        </Container>
      </Section>

      <GitHubHeatmap activity={activity} username={username} />

      {!isDegraded(activity) && (
        <>
          <Repositories activity={activity} />
          <LanguageBreakdown activity={activity} />
        </>
      )}
    </>
  );
}

/**
 * Repository cards.
 *
 * Pinned repositories first when GitHub reports any, because pinning is a deliberate
 * editorial choice and a better default than "most recently pushed" — which surfaces
 * whatever happened to be touched last, config tweaks included.
 */
function Repositories({ activity }: { activity: GitHubActivity }) {
  const repos = activity.pinned.length > 0 ? activity.pinned : activity.repositories;
  if (repos.length === 0) return null;

  const pinned = activity.pinned.length > 0;

  return (
    <Section labelledBy="repos-heading" spacing="tight" className="bg-surface">
      <Container>
        <div className="flex flex-col gap-8">
          <SectionHeading
            id="repos-heading"
            // The Pinned/Recent state moved INTO the title rather than being
            // dropped with the other eyebrows. It is the one eyebrow on this page
            // that carried information the heading did not — which set of
            // repositories is on screen — and an eyebrow budget is a reason to
            // stop decorating, not a reason to delete a fact.
            title={pinned ? "Pinned repositories" : "Recent repositories"}
            description={
              pinned
                ? "The repositories pinned on the profile."
                : "Public, non-fork repositories, most recently pushed first."
            }
          />

          <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {repos.map((repo, index) => (
              <Reveal
                as="li"
                key={repo.full_name}
                delay={Math.min(index, 5) * 60}
                className="flex"
              >
                <RepositoryCard repo={repo} />
              </Reveal>
            ))}
          </ul>
        </div>
      </Container>
    </Section>
  );
}

function RepositoryCard({ repo }: { repo: Repository }) {
  return (
    <Card interactive className="group relative isolate flex w-full flex-col gap-3 p-5">
      <div className="flex items-start justify-between gap-3">
        <h3 className="text-sm font-semibold text-foreground">
          <a
            href={repo.url}
            target="_blank"
            rel="noopener noreferrer"
            // Stretched link, so the whole card is the target.
            className="after:absolute after:inset-0 after:content-[''] outline-none focus-visible:underline"
          >
            {repo.name}
            <span className="sr-only"> on GitHub (opens in a new tab)</span>
          </a>
        </h3>
        <GithubIcon className="size-4 shrink-0 text-subtle-foreground transition-colors group-hover:text-brand-fg" />
      </div>

      {repo.description && (
        <p className="line-clamp-3 text-sm leading-relaxed text-muted-foreground">
          {repo.description}
        </p>
      )}

      {repo.topics.length > 0 && (
        <ul className="flex flex-wrap gap-1.5">
          {repo.topics.slice(0, 4).map((topic) => (
            <li key={topic}>
              <Badge variant="outline" size="sm">
                {topic}
              </Badge>
            </li>
          ))}
        </ul>
      )}

      <div className="mt-auto flex items-center gap-4 pt-2 text-xs text-subtle-foreground">
        {repo.language && (
          <span className="inline-flex items-center gap-1.5">
            {/*
              GitHub's own language colour, which arrives as a hex string from the
              API and therefore has to be an inline style — a Tailwind class cannot
              be generated for an arbitrary runtime value.
            */}
            <span
              aria-hidden
              className="size-2.5 rounded-full"
              style={{ backgroundColor: repo.language_color || "currentColor" }}
            />
            {repo.language}
          </span>
        )}
        {repo.stars > 0 && (
          <span className="inline-flex items-center gap-1 tabular-nums">
            <Star aria-hidden className="size-3.5" />
            {formatNumber(repo.stars)}
            <span className="sr-only">stars</span>
          </span>
        )}
        {repo.forks > 0 && (
          <span className="inline-flex items-center gap-1 tabular-nums">
            <GitFork aria-hidden className="size-3.5" />
            {formatNumber(repo.forks)}
            <span className="sr-only">forks</span>
          </span>
        )}
        {repo.archived && (
          <Badge variant="warning" size="sm">
            Archived
          </Badge>
        )}
      </div>

      {repo.homepage_url && (
        <a
          href={repo.homepage_url}
          target="_blank"
          rel="noopener noreferrer"
          // relative z-10 to sit above the stretched card link.
          className={buttonClass({
            variant: "ghost",
            size: "sm",
            className: "relative z-10 w-fit",
          })}
        >
          Live demo
          <span className="sr-only">(opens in a new tab)</span>
        </a>
      )}
    </Card>
  );
}

/**
 * Language breakdown.
 *
 * A stacked bar rather than a pie chart, and no charting library. The data is a set of
 * percentages that sum to 100 — a flex row of divs represents that exactly, and a
 * charting dependency would add tens of kilobytes to draw rectangles.
 */
function LanguageBreakdown({ activity }: { activity: GitHubActivity }) {
  const languages = activity.languages.slice(0, 8);
  if (languages.length === 0) return null;

  return (
    <Section labelledBy="languages-heading" spacing="tight">
      <Container>
        <div className="flex flex-col gap-8">
          <SectionHeading
            id="languages-heading"
            title="Languages by volume"
            description="Bytes of code across public repositories, aggregated from the GitHub API."
          />

          <Card className="flex flex-col gap-4 p-5">
            <div
              className="flex h-2.5 w-full overflow-hidden rounded-full bg-inset"
              role="img"
              aria-label={`Language breakdown: ${languages
                .map((language) => `${language.name} ${language.percent.toFixed(1)}%`)
                .join(", ")}`}
            >
              {languages.map((language) => (
                <span
                  key={language.name}
                  style={{
                    width: `${language.percent}%`,
                    backgroundColor: language.color || "var(--brand)",
                  }}
                  title={`${language.name} — ${language.percent.toFixed(1)}%`}
                />
              ))}
            </div>

            <ul className="flex flex-wrap gap-x-5 gap-y-2">
              {languages.map((language) => (
                <li
                  key={language.name}
                  className="inline-flex items-center gap-1.5 text-xs text-muted-foreground"
                >
                  <span
                    aria-hidden
                    className="size-2.5 rounded-full"
                    style={{ backgroundColor: language.color || "var(--brand)" }}
                  />
                  {language.name}
                  <span className="tabular-nums text-subtle-foreground">
                    {language.percent.toFixed(1)}%
                  </span>
                </li>
              ))}
            </ul>
          </Card>
        </div>
      </Container>
    </Section>
  );
}

function OpenSourceSkeleton() {
  return (
    <Section spacing="tight" aria-hidden>
      <Container>
        <div className="flex flex-col gap-8">
          <Skeleton className="h-3 w-24" />
          <Skeleton className="h-10 w-64" />
          <Skeleton style={{ height: 200 }} className="w-full rounded-xl" />
        </div>
      </Container>
    </Section>
  );
}
