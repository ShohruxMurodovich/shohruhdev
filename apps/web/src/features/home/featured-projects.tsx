import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { Container, Section, SectionHeading } from "@/components/ui";
import { buttonClass } from "@/components/ui/button";
import { Reveal } from "@/components/motion/reveal";
import { ProjectCard } from "@/features/projects/project-card";
import type { ProjectCard as ProjectCardData } from "@/lib/schemas";

export function FeaturedProjects({ projects }: { projects: ProjectCardData[] }) {
  // Renders nothing when nothing is featured, rather than an empty-state message. A
  // landing page with a "no featured projects" box looks broken; a landing page
  // without the section looks designed.
  if (projects.length === 0) return null;

  return (
    <Section labelledBy="featured-heading" className="bg-surface">
      <Container>
        <div className="flex flex-col gap-10">
          <div className="flex flex-col gap-6 sm:flex-row sm:items-end sm:justify-between">
            <SectionHeading
              id="featured-heading"
              eyebrow="Selected work"
              title="Systems that shipped"
              description="Each one states the problem it solved and the numbers it moved."
            />
            <Link
              href="/projects"
              className={buttonClass({ variant: "ghost", className: "shrink-0" })}
            >
              All projects
              <ArrowRight aria-hidden />
            </Link>
          </div>

          <ul className="grid grid-cols-1 gap-6 sm:grid-cols-2">
            {projects.map((project, index) => (
              <Reveal
                as="li"
                key={project.id}
                delay={Math.min(index, 4) * 70}
                className="flex"
              >
                <div className="flex w-full">
                  {/*
                    The first two are priority: on the landing page these are the
                    largest images above or near the fold, so they are the LCP
                    candidate. Marking all of them priority would defeat lazy loading
                    entirely.
                  */}
                  <ProjectCard project={project} priority={index < 2} />
                </div>
              </Reveal>
            ))}
          </ul>
        </div>
      </Container>
    </Section>
  );
}
