import { Badge, Card, Container, Section, SectionHeading } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import type { SkillGroup } from "@/lib/schemas";

/**
 * The skills grid.
 *
 * No proficiency meters, and that is deliberate rather than unfinished. The résumé
 * does not rate these skills, so any bar would be a number with no method behind it —
 * and a self-assigned "4/5 in PostgreSQL" is the kind of detail a senior reviewer
 * discounts on sight. The schema supports levels for when a real basis exists; the
 * seed leaves them at zero and nothing renders.
 *
 * Featured skills are emphasised instead. That is a claim about focus, which is
 * defensible, rather than a claim about measurement, which is not.
 */
export function TechStack({ groups }: { groups: SkillGroup[] }) {
  if (groups.length === 0) return null;

  return (
    <Section labelledBy="stack-heading">
      <Container>
        <div className="flex flex-col gap-10">
          <SectionHeading
            id="stack-heading"
            eyebrow="Toolkit"
            title="What I build with"
            description="Grouped as the work groups it. The Data / AI row is the differentiator — LLM tooling that shipped into a production CRM, not a side project."
          />

          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            {groups.map((group, index) => (
              <Reveal key={group.id} delay={index * 70}>
                <Card className="flex h-full flex-col gap-4 p-5">
                  <h3 className="text-sm font-semibold tracking-tight text-foreground">
                    {group.name}
                  </h3>
                  <ul className="flex flex-wrap gap-2">
                    {group.skills.map((skill) => (
                      <li key={skill.id}>
                        <Badge variant={skill.featured ? "brand" : "outline"}>
                          {skill.name}
                        </Badge>
                      </li>
                    ))}
                  </ul>
                </Card>
              </Reveal>
            ))}
          </div>
        </div>
      </Container>
    </Section>
  );
}
