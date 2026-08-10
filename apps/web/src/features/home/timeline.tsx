import {
  Award,
  Briefcase,
  FolderGit2,
  GraduationCap,
  TrendingUp,
  type LucideIcon,
} from "lucide-react";
import { Badge, Container, Section, SectionHeading } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import { cn, formatMonthYear } from "@/lib/utils";
import type { TimelineEntry, TimelineKind } from "@/lib/schemas";

/**
 * The career timeline.
 *
 * Kind → icon via a static map, for the same reason as the social icons: a dynamic
 * lucide lookup by the database's `icon` string defeats optimizePackageImports and
 * pulls the whole ~1,500-icon barrel into the bundle.
 */
const kindIcons: Record<TimelineKind, LucideIcon> = {
  work: Briefcase,
  education: GraduationCap,
  achievement: TrendingUp,
  project: FolderGit2,
  certificate: Award,
};

const kindLabels: Record<TimelineKind, string> = {
  work: "Role",
  education: "Education",
  achievement: "Milestone",
  project: "Project",
  certificate: "Certificate",
};

export function Timeline({ entries }: { entries: TimelineEntry[] }) {
  if (entries.length === 0) return null;

  return (
    <Section labelledBy="timeline-heading" className="bg-surface">
      <Container size="narrow">
        <div className="flex flex-col gap-10">
          <SectionHeading
            id="timeline-heading"
            eyebrow="Trajectory"
            title="How I got here"
            description="Frontend Developer to Engineering Team Lead, with the education that ran alongside it."
          />

          {/*
            An <ol>, because the order is the information. A <ul> would say these
            events are an unordered set, which is exactly wrong for a timeline.
          */}
          <ol className="relative flex flex-col">
            {/*
              The connecting rail. A single absolutely-positioned element rather than
              a border on each item, so it does not break between entries — and
              aria-hidden because a screen reader has the list semantics already.
            */}
            <span
              aria-hidden
              className="absolute left-[15px] top-2 bottom-2 w-px bg-border"
            />

            {entries.map((entry, index) => {
              const Icon = kindIcons[entry.kind];
              const period = entry.ended_at
                ? `${formatMonthYear(entry.occurred_at)} — ${formatMonthYear(entry.ended_at)}`
                : `${formatMonthYear(entry.occurred_at)} — Present`;

              return (
                <Reveal
                  as="li"
                  key={entry.id}
                  delay={Math.min(index, 6) * 60}
                  className="relative flex gap-4 pb-8 last:pb-0"
                >
                  <span
                    className={cn(
                      "relative z-10 grid size-8 shrink-0 place-items-center rounded-full border",
                      entry.milestone
                        ? "border-brand-border bg-brand text-brand-foreground"
                        : "border-border bg-card text-muted-foreground",
                    )}
                  >
                    <Icon aria-hidden className="size-4" />
                  </span>

                  <div className="flex min-w-0 flex-col gap-1.5 pt-0.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <time
                        // The machine-readable value is the raw ISO date; the visible
                        // text is the human one. A <time> without dateTime is just a
                        // span with extra steps.
                        dateTime={entry.occurred_at}
                        className="font-mono text-xs tabular-nums text-subtle-foreground"
                      >
                        {period}
                      </time>
                      <Badge variant={entry.milestone ? "brand" : "neutral"} size="sm">
                        {kindLabels[entry.kind]}
                      </Badge>
                    </div>

                    <h3 className="text-base font-semibold leading-snug text-foreground">
                      {entry.title}
                    </h3>

                    {entry.subtitle && (
                      <p className="text-sm text-muted-foreground">{entry.subtitle}</p>
                    )}

                    {entry.description && (
                      <p className="text-pretty text-sm leading-relaxed text-subtle-foreground">
                        {entry.description}
                      </p>
                    )}
                  </div>
                </Reveal>
              );
            })}
          </ol>
        </div>
      </Container>
    </Section>
  );
}
