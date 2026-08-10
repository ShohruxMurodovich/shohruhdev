import { notFound } from "next/navigation";
import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft, ExternalLink } from "lucide-react";
import { GithubIcon } from "@/components/icons/brands";
import { Badge, Card, Container, Divider, Prose, Section } from "@/components/ui";
import { buttonClass } from "@/components/ui/button";
import { Reveal } from "@/components/motion/reveal";
import { Markdown } from "@/components/markdown";
import { getProject, getProjectSlugs } from "@/lib/api/queries";
import { breadcrumbJsonLd, JsonLd, projectJsonLd } from "@/lib/seo/jsonld";
import { formatPeriod } from "@/lib/utils";

/**
 * Prerender every published project at build time.
 *
 * Under Cache Components this must return AT LEAST ONE param — an empty array now
 * raises `empty-generate-static-params` rather than deferring every path to the first
 * request, which is what it did in Next 15. Returning the real slug list satisfies
 * that and prerenders the whole set, which is what we want anyway: eight projects is
 * eight pages, and they change when the admin publishes rather than per request.
 *
 * A project published after the build still renders on demand, because
 * `dynamicParams` defaults to true. Setting it to false is the trap: newly published
 * content would 404 until the next deploy.
 */
export async function generateStaticParams() {
  const slugs = await getProjectSlugs();
  return slugs.map((slug) => ({ slug }));
}

export async function generateMetadata({
  params,
}: PageProps<"/projects/[slug]">): Promise<Metadata> {
  /**
   * `use cache` is required here, not optional.
   *
   * Under Cache Components, generateMetadata follows the same rules as a component:
   * fetching uncached data in it while the page itself is prerenderable is an error,
   * because it would stream metadata at request time for an otherwise static page.
   * getProject is cached, and this directive makes the whole function part of the
   * same cached scope — which also means the fetch is shared with the page body
   * rather than duplicated.
   */
  "use cache";

  const { slug } = await params;

  const project = await getProject(slug);
  if (!project) {
    // An unknown slug must not fail the metadata pass — the page below will call
    // notFound() and Next will render the 404, which needs a title of its own.
    return { title: "Project not found" };
  }

  return {
    title: project.meta_title,
    description: project.meta_description,
    alternates: { canonical: `/projects/${project.slug}` },
    openGraph: {
      title: project.meta_title,
      description: project.meta_description,
      url: `/projects/${project.slug}`,
      type: "article",
    },
    twitter: {
      card: "summary_large_image",
      title: project.meta_title,
      description: project.meta_description,
    },
  };
}

export default async function ProjectPage({ params }: PageProps<"/projects/[slug]">) {
  const { slug } = await params;

  // null means the slug does not resolve; anything else still throws and becomes a
  // 500. Swallowing every error here would turn an API outage into "this project
  // does not exist", which is both wrong and — because Google would eventually drop
  // the URL — expensive.
  const project = await getProject(slug);
  if (!project) notFound();

  const period = project.started_at
    ? formatPeriod(project.started_at, project.ended_at)
    : null;

  const sections = [
    { id: "problem", title: "The problem", body: project.problem },
    { id: "solution", title: "The solution", body: project.solution },
    { id: "challenges", title: "What made it hard", body: project.challenges },
  ].filter((section) => Boolean(section.body));

  return (
    <>
      <JsonLd data={projectJsonLd(project)} />
      <JsonLd
        data={breadcrumbJsonLd([
          { name: "Home", path: "/" },
          { name: "Projects", path: "/projects" },
          { name: project.title, path: `/projects/${project.slug}` },
        ])}
      />

      <Section spacing="tight">
        <Container size="narrow">
          <div className="flex flex-col gap-8">
            <Link
              href="/projects"
              className /*
              `min-h-6 py-1` rather than a bare inline link. A 14px line box is
              ~17px tall, which fails WCAG 2.5.8 Target Size (Minimum) — the same
              failure found in the footer during Phase 2, reappearing here because
              a small text link is the default shape for a back link.
            */="inline-flex min-h-6 w-fit items-center gap-1.5 rounded py-1 text-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              <ArrowLeft aria-hidden className="size-4" />
              All projects
            </Link>

            <header className="flex flex-col gap-4">
              <div className="flex flex-wrap items-center gap-2">
                {project.category && (
                  <Badge variant="brand">{project.category.name}</Badge>
                )}
                {project.ongoing && <Badge variant="success">Ongoing</Badge>}
                {project.role && <Badge variant="outline">{project.role}</Badge>}
              </div>

              <h1 className="text-balance text-3xl font-semibold leading-tight tracking-tight text-foreground sm:text-4xl">
                {project.title}
              </h1>

              <p className="text-pretty text-lg leading-relaxed text-muted-foreground">
                {project.summary}
              </p>

              {(project.company || period) && (
                <p className="text-sm text-subtle-foreground">
                  {project.company}
                  {project.company && period ? " · " : ""}
                  {period}
                </p>
              )}

              {(project.repo_url || project.live_url || project.case_study_url) && (
                <div className="flex flex-wrap gap-2 pt-1">
                  {project.live_url && (
                    <a
                      href={project.live_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className={buttonClass({ variant: "primary" })}
                    >
                      <ExternalLink aria-hidden />
                      Visit live site
                      <span className="sr-only">(opens in a new tab)</span>
                    </a>
                  )}
                  {project.repo_url && (
                    <a
                      href={project.repo_url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className={buttonClass({ variant: "secondary" })}
                    >
                      <GithubIcon className="size-4" />
                      Source
                      <span className="sr-only">(opens in a new tab)</span>
                    </a>
                  )}
                </div>
              )}
            </header>

            {project.metrics.length > 0 && (
              <Reveal>
                <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                  {project.metrics.map((metric) => (
                    <Card key={metric.label} className="flex flex-col gap-1 p-4">
                      <dd className="font-mono text-lg font-semibold tabular-nums text-brand-fg">
                        {metric.value}
                      </dd>
                      <dt className="text-xs leading-snug text-subtle-foreground">
                        {metric.label}
                      </dt>
                    </Card>
                  ))}
                </dl>
              </Reveal>
            )}

            <Divider />

            {sections.map((section) => (
              <Reveal key={section.id} className="flex flex-col gap-3">
                <h2 className="text-xl font-semibold tracking-tight text-foreground">
                  {section.title}
                </h2>
                <Prose>
                  {/*
                    Markdown, never MDX. This body came out of a database, and MDX
                    compiles to JavaScript — rendering it would mean anything that can
                    write a row can execute code in every visitor's browser. The API
                    enforces the same rule with a CHECK constraint.
                  */}
                  <Markdown source={section.body!} />
                </Prose>
              </Reveal>
            ))}

            {project.architecture && (
              <Reveal className="flex flex-col gap-3">
                <h2 className="text-xl font-semibold tracking-tight text-foreground">
                  Architecture
                </h2>
                <Card className="p-5">
                  <p className="font-mono text-sm leading-relaxed text-muted-foreground">
                    {project.architecture}
                  </p>
                </Card>
              </Reveal>
            )}

            <Reveal className="flex flex-col gap-3">
              <h2 className="text-xl font-semibold tracking-tight text-foreground">
                Stack
              </h2>
              <ul className="flex flex-wrap gap-2">
                {project.tech_stack.map((tech) => (
                  <li key={tech}>
                    <Badge variant="outline">{tech}</Badge>
                  </li>
                ))}
              </ul>
            </Reveal>
          </div>
        </Container>
      </Section>
    </>
  );
}
