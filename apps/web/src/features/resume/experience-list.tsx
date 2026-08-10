import { Badge, Card } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import { formatMonthYear } from "@/lib/utils";
import type { Experience } from "@/lib/schemas";

/**
 * Employment history.
 *
 * Shared by /about and /resume so the two cannot drift — a résumé page that disagrees
 * with the about page about a job title is the kind of detail that costs credibility
 * with exactly the reader this site is for.
 *
 * An `<ol>`, because employment order is information. Reverse-chronological, which the
 * API already provides via `ended_at DESC NULLS FIRST` — the NULLS FIRST matters, or
 * the current role sorts to the bottom.
 */
export function ExperienceList({
  experiences,
  compact = false,
}: {
  experiences: Experience[];
  /** Drops the tech-stack row, for the print-oriented résumé layout. */
  compact?: boolean;
}) {
  if (experiences.length === 0) return null;

  return (
    <ol className="flex flex-col gap-4">
      {experiences.map((role, index) => (
        <Reveal as="li" key={role.id} delay={Math.min(index, 4) * 70}>
          <Card className="flex flex-col gap-4 p-6">
            <header className="flex flex-col gap-2">
              <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
                <h3 className="text-base font-semibold text-foreground">{role.title}</h3>
                <p className="font-mono text-xs tabular-nums text-subtle-foreground">
                  <time dateTime={role.started_at}>
                    {formatMonthYear(role.started_at)}
                  </time>
                  {" — "}
                  {role.ended_at ? (
                    <time dateTime={role.ended_at}>{formatMonthYear(role.ended_at)}</time>
                  ) : (
                    "Present"
                  )}
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-sm">
                <span className="font-medium text-brand-fg">{role.company}</span>
                {role.location && (
                  <span className="text-subtle-foreground">{role.location}</span>
                )}
                {role.employment_type && (
                  /*
                    Rendered verbatim, including "Part-time, concurrent with
                    REALSOFT". That phrasing is the résumé's own and it carries real
                    information — two overlapping roles is a fact a reader will
                    otherwise try to reconcile as an error.
                  */
                  <Badge variant="outline" size="sm">
                    {role.employment_type}
                  </Badge>
                )}
                {role.current && (
                  <Badge variant="success" size="sm">
                    Current
                  </Badge>
                )}
              </div>
            </header>

            {role.highlights.length > 0 && (
              <ul className="flex flex-col gap-2">
                {role.highlights.map((highlight, highlightIndex) => (
                  <li
                    key={highlightIndex}
                    className="flex gap-2.5 text-sm leading-relaxed text-muted-foreground"
                  >
                    {/*
                      A styled bullet rather than list-disc, so the marker colour is a
                      token. aria-hidden because the <li> already conveys list
                      membership — a screen reader announcing the bullet character
                      would be reading decoration.
                    */}
                    <span
                      aria-hidden
                      className="mt-[0.55em] size-1 shrink-0 rounded-full bg-brand-fg"
                    />
                    <span className="text-pretty">{highlight}</span>
                  </li>
                ))}
              </ul>
            )}

            {!compact && role.tech_stack.length > 0 && (
              <ul className="flex flex-wrap gap-1.5 border-t border-border pt-3">
                {role.tech_stack.map((tech) => (
                  <li key={tech}>
                    <Badge variant="neutral" size="sm">
                      {tech}
                    </Badge>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </Reveal>
      ))}
    </ol>
  );
}
