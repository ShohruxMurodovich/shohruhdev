import { Suspense } from "react";
import type { Metadata } from "next";
import { Rss } from "lucide-react";
import { Container, Section, SectionHeading, Skeleton } from "@/components/ui";
import { buttonClass } from "@/components/ui/button";
import { Reveal } from "@/components/motion/reveal";
import { PostCard } from "@/features/blog/post-card";
import { PostFilters } from "@/features/blog/post-filters";
import { Pagination } from "@/components/ui/pagination";
import { getBlogFilters, getPosts } from "@/lib/api/queries";
import { itemListJsonLd, JsonLd } from "@/lib/seo/jsonld";
import { siteUrl } from "@/lib/env";

export const metadata: Metadata = {
  title: "Writing",
  description:
    "Notes on building production systems: Postgres behaviour worth knowing, security boundaries that hold, and the failures that stay quiet until they matter.",
  alternates: {
    canonical: "/blog",
    // Discoverable by feed readers from the page itself, which is how autodiscovery
    // works — a link in the footer is for humans, this is for software.
    types: { "application/rss+xml": [{ url: "/blog/rss.xml", title: "shohruhdev.uz" }] },
  },
};

const perPage = 10;

/**
 * The blog index.
 *
 * `searchParams` is a promise and is NOT awaited here. Under Cache Components,
 * awaiting it in the page body defers the whole route to request time and Next
 * raises `blocking-route`. Passing the promise to a Suspense-wrapped child lets the
 * heading, filter bar and footer prerender as a static shell while only the list
 * streams.
 */
export default function BlogPage({ searchParams }: PageProps<"/blog">) {
  return (
    <Section labelledBy="blog-heading">
      <Container>
        <div className="flex flex-col gap-10">
          <div className="flex flex-wrap items-end justify-between gap-4">
            <SectionHeading
              id="blog-heading"
              as="h1"
              eyebrow="Writing"
              title="Notes from the build"
              description="Mostly things that were harder than they looked, written down while the details were still fresh. Every claim here is checkable against the code."
            />

            <a
              href="/blog/rss.xml"
              className={buttonClass({ variant: "secondary", size: "sm" })}
            >
              <Rss aria-hidden />
              RSS
            </a>
          </div>

          {/* Cached, so it is part of the static shell. */}
          <Suspense fallback={<FiltersSkeleton />}>
            <Filters />
          </Suspense>

          <Suspense fallback={<ListSkeleton />}>
            <PostList searchParams={searchParams} />
          </Suspense>
        </div>
      </Container>
    </Section>
  );
}

async function Filters() {
  const filters = await getBlogFilters();
  return <PostFilters filters={filters} />;
}

async function PostList({ searchParams }: Pick<PageProps<"/blog">, "searchParams">) {
  const params = await searchParams;

  const page = toPositiveInt(params.page) ?? 1;
  const category = firstValue(params.category);
  const tag = allValues(params.tag);

  const posts = await getPosts({ page, perPage, category, tag });

  if (posts.items.length === 0) {
    return (
      <div className="rounded-xl border border-dashed border-border-control px-6 py-16 text-center">
        <p className="text-sm font-medium text-foreground">
          No posts match those filters.
        </p>
        <p className="mt-1 text-sm text-muted-foreground">
          Tags combine as an intersection — try removing one.
        </p>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-10">
      {/*
        An ItemList describing the VISIBLE page, not the whole archive. Claiming
        every post in a list that shows ten would be structured-data spam.
      */}
      <JsonLd
        data={itemListJsonLd(
          posts.items.map((post) => ({
            name: post.title,
            url: `${siteUrl}/blog/${post.slug}`,
            description: post.excerpt,
          })),
        )}
      />

      <ul className="grid grid-cols-1 gap-6 md:grid-cols-2">
        {posts.items.map((post, index) => (
          <Reveal
            as="li"
            key={post.id}
            // Capped stagger: multiplying indefinitely would make the tenth card
            // wait most of a second, which reads as slow rather than choreographed.
            delay={Math.min(index, 5) * 60}
            className="flex"
          >
            <PostCard post={post} />
          </Reveal>
        ))}
      </ul>

      <Pagination
        page={posts.page}
        totalPages={posts.totalPages}
        hasNext={posts.hasNext}
        hasPrev={posts.hasPrev}
      />
    </div>
  );
}

function FiltersSkeleton() {
  return (
    <div className="flex flex-col gap-4">
      <Skeleton className="h-4 w-16" />
      <div className="flex flex-wrap gap-2">
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className="h-8 w-24 rounded-full" />
        ))}
      </div>
    </div>
  );
}

function ListSkeleton() {
  return (
    <ul className="grid grid-cols-1 gap-6 md:grid-cols-2">
      {Array.from({ length: 4 }, (_, i) => (
        <li key={i}>
          <Skeleton className="h-56 w-full rounded-xl" />
        </li>
      ))}
    </ul>
  );
}

/**
 * A query parameter is `string | string[] | undefined`. These three helpers narrow
 * that at the boundary so nothing downstream has to.
 */
function firstValue(value: string | string[] | undefined): string | undefined {
  if (Array.isArray(value)) return value[0];
  return value;
}

function allValues(value: string | string[] | undefined): string[] | undefined {
  if (value === undefined) return undefined;
  return Array.isArray(value) ? value : [value];
}

function toPositiveInt(value: string | string[] | undefined): number | undefined {
  const raw = firstValue(value);
  if (!raw) return undefined;
  const n = Number.parseInt(raw, 10);
  // `?page=abc` falls back to page 1 rather than erroring — it is almost always a
  // broken link or a crawler, and the API clamps the value anyway.
  return Number.isFinite(n) && n > 0 ? n : undefined;
}
