import { GithubIcon } from "@/components/icons/brands";
import { Card, Container, Section, SectionHeading } from "@/components/ui";
import { buttonClass } from "@/components/ui/button";
import { cn, formatNumber } from "@/lib/utils";
import { isDegraded, type Degraded } from "@/lib/api/client";
import type { GitHubActivity } from "@/lib/schemas";

/**
 * The GitHub contribution heatmap.
 *
 * Handles the degraded case as a first-class state, not an error. The contribution
 * calendar is GraphQL-only and needs a token — the REST API genuinely cannot return
 * it — so with no `GITHUB_TOKEN` configured the API answers 200 with
 * `meta.degraded` and this renders an honest explanation plus a link to the profile.
 *
 * That is better than three alternatives: an error boundary (the rest of the page is
 * fine), a skeleton that never resolves (a permanent fake loading state is a lie), or
 * hiding the section (the visitor cannot tell that GitHub activity exists at all).
 */

/** The five contribution levels, mapped to the brand ramp. */
const levelClasses = [
  // Level 0 uses --inset rather than transparent, so empty days are visible as a grid
  // instead of leaving holes that make the shape hard to read.
  "bg-inset",
  "bg-brand-900",
  "bg-brand-800",
  "bg-brand-600",
  "bg-brand-400",
] as const;

export function GitHubHeatmap({
  activity,
  username,
}: {
  activity: GitHubActivity | Degraded;
  username: string;
}) {
  const profileUrl = `https://github.com/${username}`;

  return (
    <Section labelledBy="github-heading" spacing="tight">
      <Container>
        <div className="flex flex-col gap-8">
          <div className="flex flex-col gap-6 sm:flex-row sm:items-end sm:justify-between">
            <SectionHeading
              id="github-heading"
              eyebrow="Open source"
              title="Contribution activity"
              description={
                isDegraded(activity) || !activity.calendar
                  ? undefined
                  : `${formatNumber(activity.calendar.total_contributions)} contributions in the last year.`
              }
            />
            <a
              href={profileUrl}
              target="_blank"
              rel="noopener noreferrer"
              className={buttonClass({ variant: "secondary", className: "shrink-0" })}
            >
              <GithubIcon className="size-4" />@{username}
              <span className="sr-only">(opens in a new tab)</span>
            </a>
          </div>

          {isDegraded(activity) || !activity.calendar ? (
            <DegradedNotice reason={isDegraded(activity) ? activity.reason : undefined} />
          ) : (
            <Calendar calendar={activity.calendar} fetchedAt={activity.fetched_at} />
          )}
        </div>
      </Container>
    </Section>
  );
}

function Calendar({
  calendar,
  fetchedAt,
}: {
  calendar: NonNullable<GitHubActivity["calendar"]>;
  fetchedAt: string;
}) {
  return (
    <Card className="flex flex-col gap-4 p-5">
      {/*
        `scroll-x` because a year of contributions is 53 columns wide and cannot fit a
        375px screen. The scroller is on this container, not the page — a page that
        scrolls sideways is a bug, a widget that does is a feature.
      */}
      <div className="scroll-x -mx-1 px-1 pb-2">
        <div
          className="flex gap-[3px]"
          // One label for the whole grid rather than 365 individual cells. A screen
          // reader walking every day of the year is unusable; the total is the
          // information, and it is in the heading above.
          role="img"
          aria-label={`Contribution heatmap: ${calendar.total_contributions} contributions between ${calendar.from} and ${calendar.to}`}
        >
          {calendar.weeks.map((week, weekIndex) => (
            <div key={weekIndex} className="flex flex-col gap-[3px]">
              {week.days.map((day) => (
                <span
                  key={day.date}
                  // A native title, so hovering a cell shows the date and count
                  // without a JavaScript tooltip and without making this a Client
                  // Component.
                  title={`${day.date}: ${day.count} contribution${day.count === 1 ? "" : "s"}`}
                  className={cn(
                    "size-[11px] rounded-[2px]",
                    levelClasses[day.level] ?? levelClasses[0],
                  )}
                />
              ))}
            </div>
          ))}
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-3">
        <div className="flex items-center gap-1.5 text-2xs text-subtle-foreground">
          <span>Less</span>
          {levelClasses.map((className, level) => (
            <span
              key={level}
              aria-hidden
              className={cn("size-[11px] rounded-[2px]", className)}
            />
          ))}
          <span>More</span>
        </div>
        {/*
          The fetch time, stated plainly. This data is cached for hours, so implying
          it is live would be dishonest — and "updated 3 hours ago" is information a
          reader can act on.
        */}
        <p className="text-2xs text-subtle-foreground">
          Cached from GitHub · fetched{" "}
          <time dateTime={fetchedAt}>
            {new Date(fetchedAt).toISOString().slice(0, 16).replace("T", " ")} UTC
          </time>
        </p>
      </div>
    </Card>
  );
}

/**
 * The honest empty state.
 *
 * Says what is missing and why, rather than showing a spinner forever. `reason` comes
 * straight from the API's `meta.reason`, which names the actual cause — no token, a
 * GitHub 401, a network failure.
 */
function DegradedNotice({ reason }: { reason?: string }) {
  return (
    <Card className="flex flex-col items-start gap-3 border-dashed p-6">
      <p className="text-sm font-medium text-foreground">
        Contribution data is not available right now.
      </p>
      <p className="max-w-xl text-sm leading-relaxed text-muted-foreground">
        GitHub&rsquo;s contribution calendar is only exposed through its GraphQL API,
        which rejects unauthenticated requests — so this widget needs a personal access
        token that has not been configured. Everything else on the page is unaffected.
      </p>
      {reason && <p className="font-mono text-2xs text-subtle-foreground">{reason}</p>}
    </Card>
  );
}
