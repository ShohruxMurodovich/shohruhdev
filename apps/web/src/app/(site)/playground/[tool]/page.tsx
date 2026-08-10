import { notFound } from "next/navigation";
import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import { Container, Section } from "@/components/ui";
import { findTool, toolSlugs, tools } from "@/features/playground/registry";
import { ToolLoader } from "@/features/playground/tool-loader";
import { breadcrumbJsonLd, JsonLd } from "@/lib/seo/jsonld";

/**
 * Every tool is a real, prerendered page.
 *
 * Not a single `/playground` route with client-side tabs: each tool gets its own
 * URL, its own title and description, and its own entry in the sitemap. That is
 * the difference between thirteen pages a search engine can rank and one page with
 * thirteen hidden panels.
 *
 * `dynamicParams` stays at its default of true, but nothing can reach an
 * unregistered slug — the registry is the source of truth and the page 404s below.
 */
export function generateStaticParams() {
  return toolSlugs.map((tool) => ({ tool }));
}

export async function generateMetadata({
  params,
}: PageProps<"/playground/[tool]">): Promise<Metadata> {
  const { tool: slug } = await params;
  const tool = findTool(slug);

  if (!tool) return { title: "Tool not found" };

  return {
    title: tool.name,
    description: tool.description,
    keywords: tool.keywords,
    alternates: { canonical: `/playground/${tool.slug}` },
    openGraph: {
      title: `${tool.name} — shohruhdev.uz`,
      description: tool.description,
      url: `/playground/${tool.slug}`,
      type: "website",
    },
  };
}

export default async function ToolPage({ params }: PageProps<"/playground/[tool]">) {
  const { tool: slug } = await params;
  const tool = findTool(slug);
  if (!tool) notFound();

  const related = tools.filter((t) => t.group === tool.group && t.slug !== tool.slug);

  return (
    <>
      <JsonLd
        data={breadcrumbJsonLd([
          { name: "Home", path: "/" },
          { name: "Playground", path: "/playground" },
          { name: tool.name, path: `/playground/${tool.slug}` },
        ])}
      />

      <Section spacing="tight">
        <Container>
          <div className="flex flex-col gap-8">
            <Link
              href="/playground"
              className="inline-flex min-h-6 w-fit items-center gap-1.5 rounded py-1 text-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              <ArrowLeft aria-hidden className="size-4" />
              All tools
            </Link>

            <header className="flex flex-col gap-3">
              <div className="flex items-center gap-3">
                <span className="grid size-10 shrink-0 place-items-center rounded-lg bg-brand-subtle">
                  <tool.icon className="size-5 text-brand-fg" aria-hidden />
                </span>
                <h1 className="text-2xl font-semibold tracking-tight text-foreground sm:text-3xl">
                  {tool.name}
                </h1>
              </div>
              <p className="max-w-2xl text-pretty leading-relaxed text-muted-foreground">
                {tool.description}
              </p>
            </header>

            {/*
              The client launcher. This is the only thing on the page that pulls in
              a tool's code, and it does so through a `dynamic()` thunk — so the
              route's own bundle stays the size of the chrome above.
            */}
            <ToolLoader slug={tool.slug} />

            {related.length > 0 && (
              <nav aria-labelledby="related-tools" className="mt-4 flex flex-col gap-3">
                <h2
                  id="related-tools"
                  className="text-xs font-semibold uppercase tracking-wider text-subtle-foreground"
                >
                  Related
                </h2>
                <ul className="flex flex-wrap gap-2">
                  {related.map((other) => (
                    <li key={other.slug}>
                      <Link
                        href={`/playground/${other.slug}`}
                        className="inline-flex min-h-8 items-center gap-2 rounded-full border border-border-control px-3 text-xs font-medium text-muted-foreground outline-none transition-colors hover:border-border-strong hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        <other.icon className="size-3.5" aria-hidden />
                        {other.name}
                      </Link>
                    </li>
                  ))}
                </ul>
              </nav>
            )}
          </div>
        </Container>
      </Section>
    </>
  );
}
