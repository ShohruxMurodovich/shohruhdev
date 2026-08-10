import { GraduationCap, Languages as LanguagesIcon } from "lucide-react";
import { Badge, Card, Container, Section, SectionHeading } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import { formatMonthYear } from "@/lib/utils";
import type { Education as EducationEntry, Language } from "@/lib/schemas";

/**
 * Education and spoken languages.
 *
 * The `expected` flag is load-bearing rather than cosmetic: it renders
 * "Expected 2027" instead of a completion date. Presenting an in-progress degree as
 * awarded is a misrepresentation, and it is one a recruiter can check.
 */
export function Education({
  education,
  languages,
}: {
  education: EducationEntry[];
  languages: Language[];
}) {
  if (education.length === 0 && languages.length === 0) return null;

  return (
    <Section labelledBy="education-heading" spacing="tight">
      <Container>
        <div className="flex flex-col gap-10">
          <SectionHeading
            id="education-heading"
            eyebrow="Background"
            title="Education & languages"
          />

          <div className="grid grid-cols-1 gap-4 lg:grid-cols-3">
            {education.length > 0 && (
              <ul className="flex flex-col gap-4 lg:col-span-2">
                {education.map((entry, index) => (
                  <Reveal as="li" key={entry.id} delay={index * 70}>
                    <Card className="flex h-full gap-4 p-5">
                      <span
                        aria-hidden
                        className="grid size-9 shrink-0 place-items-center rounded-lg bg-inset text-brand-fg"
                      >
                        <GraduationCap className="size-4" />
                      </span>

                      <div className="flex min-w-0 flex-col gap-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <h3 className="text-sm font-semibold text-foreground">
                            {entry.institution}
                          </h3>
                          {entry.expected && (
                            <Badge variant="warning" size="sm">
                              In progress
                            </Badge>
                          )}
                        </div>

                        {(entry.degree || entry.field) && (
                          <p className="text-sm text-muted-foreground">
                            {[entry.degree, entry.field].filter(Boolean).join(" · ")}
                          </p>
                        )}

                        <p className="font-mono text-xs tabular-nums text-subtle-foreground">
                          {entry.expected
                            ? // The honest form for an unfinished degree. There is no
                              // end date to show, and inventing one would claim a
                              // qualification that has not been awarded.
                              `Expected ${expectedYear(entry)}`
                            : `${formatMonthYear(entry.started_at)} — ${
                                entry.ended_at
                                  ? formatMonthYear(entry.ended_at)
                                  : "Present"
                              }`}
                        </p>

                        {entry.description && (
                          <p className="text-pretty text-sm leading-relaxed text-subtle-foreground">
                            {entry.description}
                          </p>
                        )}
                      </div>
                    </Card>
                  </Reveal>
                ))}
              </ul>
            )}

            {languages.length > 0 && (
              <Reveal delay={140}>
                <Card className="flex h-full flex-col gap-4 p-5">
                  <div className="flex items-center gap-2">
                    <LanguagesIcon aria-hidden className="size-4 text-brand-fg" />
                    <h3 className="text-sm font-semibold text-foreground">Languages</h3>
                  </div>
                  <dl className="flex flex-col gap-2.5">
                    {languages.map((language) => (
                      <div
                        key={language.id}
                        className="flex items-baseline justify-between gap-3"
                      >
                        <dt className="text-sm text-muted-foreground">{language.name}</dt>
                        <dd className="font-mono text-xs text-subtle-foreground">
                          {language.proficiency}
                        </dd>
                      </div>
                    ))}
                  </dl>
                </Card>
              </Reveal>
            )}
          </div>
        </div>
      </Container>
    </Section>
  );
}

/**
 * The expected completion year.
 *
 * Read from `ended_at` when the API supplied one alongside `expected`, otherwise the
 * seeded description carries it. Falls back to the start year rather than rendering
 * "Expected undefined" — a visible blank is worse than an imprecise date.
 */
function expectedYear(entry: EducationEntry): string {
  const source = entry.ended_at ?? entry.started_at;
  // The description holds the year for the in-progress degree, since ended_at is
  // deliberately null there. Prefer a four-digit year found in it.
  const fromDescription = /\b(20\d{2})\b/.exec(entry.description ?? "");
  return fromDescription?.[1] ?? source.slice(0, 4);
}
