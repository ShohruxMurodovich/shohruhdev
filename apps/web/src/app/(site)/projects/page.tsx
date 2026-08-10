import { Suspense } from "react";
import type { Metadata } from "next";
import { Container, Section, SectionHeading, Skeleton } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import { ProjectCard } from "@/features/projects/project-card";
import { ProjectFilters } from "@/features/projects/project-filters";
import { Pagination } from "@/features/projects/pagination";
import { getProjectFilters, getProjects } from "@/lib/api/queries";
import { itemListJsonLd, JsonLd } from "@/lib/seo/jsonld";
import { siteUrl } from "@/lib/env";

export const metadata: Metadata = {
  title: "Projects",
  description:
    "FinTech, EdTech and enterprise systems — billing platforms, examination infrastructure at 10,000+ concurrent sessions, digital signatures for 15+ banks, and LLM tooling shipped to production.",
  alternates: { canonical: "/projects" },
};

/**
 * The projects index.
 *
 * `searchParams` is a promise and is NOT awaited here. Under Cache Components,
 * awaiting it in the page body would make the whole route defer to request time and
 * Next raises `blocking-route`. Passing the promise down to a Suspense-wrapped child
 * lets the heading, filter bar and footer prerender as a static shell while only the
 * grid streams — which is the entire point of the model.
 */
export default function ProjectsPage({ searchParams }: PageProps<"/projects">) {
  return (
    <Section labelledBy="projects-heading">
      <Container>
        <div className="flex flex-col gap-10">
          <SectionHeading
            id="projects-heading"
            as="h1"
            eyebrow="Selected work"
            title="Projects"
            description="Systems built end to end across FinTech, EdTech and enterprise software. Each entry states the problem it solved and the numbers it moved."
          />

          {/* Cached, so it is part of the static shell. */}
          <Suspense fallback={<FiltersSkeleton />}>
            <Filters />
          </Suspense>

          <Suspense fallback={<GridSkeleton />}>
            <ProjectGrid searchParams={searchParams} />
          </Suspense>
        </div>
      </Container>
    </Section>
  );
}

async function Filters() {
  const filters = await getProjectFilters();
  return <ProjectFilters filters={filters} />;
}

async function ProjectGrid({
  searchParams,
}: Pick<PageProps<"/projects">, "searchParams">) {
  const params = await searchParams;

  const page = toPositiveInt(params.page) ?? 1;
  const category = firstValue(params.category);
  const tech = allValues(params.tech);

  const projects = await getProjects({ page, perPage: 9, category, tech });

  if (projects.items.length === 0) {
    return (
      <div className="rounded-xl border border-dashed border-border-control px-6 py-16 text-center">
        <p className="text-sm font-medium text-foreground">
          No projects match those filters.
        </p>
        <p className="mt-1 text-sm text-muted-foreground">
          Try removing a technology or choosing a different domain.
        </p>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-10">
      {/*
        An ItemList describing the visible page, not the whole collection. Claiming
        every project in a list that shows nine would be structured-data spam.
      */}
      <JsonLd
        data={itemListJsonLd(
          projects.items.map((project) => ({
            name: project.title,
            url: `${siteUrl}/projects/${project.slug}`,
            description: project.summary,
          })),
        )}
      />

      <ul className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3">
        {projects.items.map((project, index) => (
          <Reveal
            as="li"
            key={project.id}
            // Capped stagger. Multiplying indefinitely would make the ninth card
            // wait most of a second, which reads as slow rather than choreographed.
            delay={Math.min(index, 5) * 60}
            className="flex"
          >
            <div className="flex w-full">
              <ProjectCard
                project={project}
                // Only the first row is priority. Marking every image priority
                // removes the lazy-loading benefit entirely and floods the
                // connection on first paint.
                priority={index < 3}
              />
            </div>
          </Reveal>
        ))}
      </ul>

      {projects.totalPages > 1 && (
        <Pagination
          page={projects.page}
          totalPages={projects.totalPages}
          hasNext={projects.hasNext}
          hasPrev={projects.hasPrev}
        />
      )}
    </div>
  );
}

function FiltersSkeleton() {
  return (
    <div className="flex flex-col gap-4">
      <Skeleton className="h-3 w-16" />
      <div className="flex gap-2">
        {[64, 56, 80, 48].map((width) => (
          <Skeleton key={width} className="h-8 rounded-full" style={{ width }} />
        ))}
      </div>
    </div>
  );
}

function GridSkeleton() {
  return (
    <div
      className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3"
      // One live region for the whole grid, not one per card. Announcing "loading"
      // nine times is worse than announcing it once.
      role="status"
      aria-label="Loading projects"
    >
      {Array.from({ length: 6 }, (_, index) => (
        <div
          key={index}
          className="flex flex-col overflow-hidden rounded-xl border border-border bg-card"
        >
          <Skeleton className="aspect-[16/9] w-full rounded-none" />
          <div className="flex flex-col gap-3 p-5">
            <Skeleton className="h-4 w-3/4" />
            <Skeleton className="h-3 w-1/3" />
            <Skeleton className="h-3 w-full" />
            <Skeleton className="h-3 w-5/6" />
          </div>
        </div>
      ))}
    </div>
  );
}

/**
 * Query-parameter readers.
 *
 * searchParams values are `string | string[] | undefined` because a key can repeat.
 * Every one of these handles all three cases — `params.category` typed as a string
 * and used directly is the classic bug, and it surfaces as `?category=a&category=b`
 * producing `["a","b"]` where a string was expected.
 */
function firstValue(value: string | string[] | undefined): string | undefined {
  if (Array.isArray(value)) return value[0];
  return value;
}

function allValues(value: string | string[] | undefined): string[] {
  if (value === undefined) return [];
  return Array.isArray(value) ? value : [value];
}

function toPositiveInt(value: string | string[] | undefined): number | undefined {
  const raw = firstValue(value);
  if (!raw) return undefined;
  const parsed = Number.parseInt(raw, 10);
  // Negative and non-numeric values fall back to the default rather than erroring.
  // A mangled URL from a crawler should render page 1, not a 400.
  return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined;
}
