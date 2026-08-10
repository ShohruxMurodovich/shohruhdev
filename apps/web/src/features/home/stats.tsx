import { Briefcase, Building2, Layers, Rocket } from "lucide-react";
import { Card, Container, Section } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import type { Stats as StatsData } from "@/lib/schemas";

/**
 * The statistics row.
 *
 * A Server Component with no counting animation, and that is the deliberate choice.
 * A count-up needs client JavaScript, an IntersectionObserver and a rAF loop to
 * animate four numbers that a visitor can read instantly — and it makes the figures
 * briefly WRONG on screen, which for numbers that are the credibility of the page is
 * the wrong trade. Each card fades in via CSS instead.
 *
 * `years_experience` is the union of employment intervals rather than their sum: two
 * of the roles overlap, and summing would claim 3.8 years where the résumé says 3+.
 * The API computes it with range_agg for exactly that reason.
 */
export function Stats({ stats }: { stats: StatsData }) {
  const items = [
    {
      icon: Briefcase,
      // floor, not round. 3.17 years must not present as "4 years" — rounding up
      // years of experience is the sort of small overstatement a senior reviewer
      // notices, and it is trivially checkable against the dates below it.
      value: `${Math.floor(stats.years_experience)}+`,
      label: "Years of commercial experience",
      hint: "Overlapping roles counted once",
    },
    {
      icon: Rocket,
      value: String(stats.project_count),
      label: "Systems shipped",
      hint: "FinTech, EdTech and enterprise",
    },
    {
      icon: Building2,
      value: String(stats.company_count),
      label: "Companies",
      hint: "Frontend Developer → Team Lead",
    },
    {
      icon: Layers,
      value: `${stats.tech_count}+`,
      label: "Technologies in production",
      hint: "Across every role, not a wishlist",
    },
  ];

  return (
    <Section spacing="tight" labelledBy="stats-heading">
      <Container>
        {/* The section needs a name for its landmark, but the numbers speak for
            themselves on screen — so the heading is visually hidden rather than
            rendered and then fought with CSS. */}
        <h2 id="stats-heading" className="sr-only">
          By the numbers
        </h2>

        <dl className="grid grid-cols-2 gap-3 sm:gap-4 lg:grid-cols-4">
          {items.map((item, index) => (
            <Reveal key={item.label} delay={index * 70}>
              <Card className="flex h-full flex-col gap-2 p-5">
                <item.icon aria-hidden className="size-4 text-brand-fg" />
                {/*
                  dd before dt in the DOM.
                  Visually the number leads, and a <dl> permits the value before the
                  term as long as they are paired — which they are, one pair per Card.
                  tabular-nums keeps the digits aligned across the row.
                */}
                <dd className="font-mono text-2xl font-semibold tabular-nums leading-none text-foreground sm:text-3xl">
                  {item.value}
                </dd>
                <dt className="text-xs font-medium leading-snug text-muted-foreground">
                  {item.label}
                </dt>
                <p className="mt-auto text-2xs leading-snug text-subtle-foreground">
                  {item.hint}
                </p>
              </Card>
            </Reveal>
          ))}
        </dl>
      </Container>
    </Section>
  );
}
