import { Suspense } from "react";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import Link from "next/link";
import { ArrowLeft, Clock } from "lucide-react";
import { Badge, Container, Divider, Section, Skeleton } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import { PostCard } from "@/features/blog/post-card";
import { Article } from "@/features/blog/article";
import { CommentThread } from "@/features/blog/comment-thread";
import { ReadingProgress } from "@/features/blog/reading-progress";
import { getComments, getPost, getPostSlugs, getRelatedPosts } from "@/lib/api/queries";
import { articleJsonLd, breadcrumbJsonLd, JsonLd } from "@/lib/seo/jsonld";
import { formatDate } from "@/lib/utils";

/**
 * Prerender every published article at build time.
 *
 * Under Cache Components this must return at least one param — an empty array
 * raises `empty-generate-static-params` rather than deferring to the first request.
 *
 * A post published after the build still renders on demand, because `dynamicParams`
 * defaults to true. Setting it to false is the trap: newly published writing would
 * 404 until the next deploy.
 */
export async function generateStaticParams() {
  const slugs = await getPostSlugs();
  return slugs.map((slug) => ({ slug }));
}

export async function generateMetadata({
  params,
}: PageProps<"/blog/[slug]">): Promise<Metadata> {
  // Required, not optional: under Cache Components, generateMetadata follows the
  // same rules as a component, and fetching uncached data here while the page is
  // prerenderable is an error. It also shares the fetch with the page body rather
  // than duplicating it.
  "use cache";

  const { slug } = await params;

  const post = await getPost(slug);
  if (!post) {
    // An unknown slug must not fail the metadata pass — the page below calls
    // notFound() and Next renders the 404, which needs a title of its own.
    return { title: "Post not found" };
  }

  return {
    title: post.meta_title,
    description: post.meta_description,
    alternates: { canonical: `/blog/${post.slug}` },
    openGraph: {
      title: post.meta_title,
      description: post.meta_description,
      url: `/blog/${post.slug}`,
      type: "article",
      publishedTime: post.published_at,
      modifiedTime: post.updated_at,
      tags: post.tags.map((tag) => tag.name),
    },
    twitter: {
      card: "summary_large_image",
      title: post.meta_title,
      description: post.meta_description,
    },
  };
}

export default async function PostPage({ params }: PageProps<"/blog/[slug]">) {
  const { slug } = await params;

  // null means the slug does not resolve; anything else still throws and becomes a
  // 500. Swallowing every error here would turn an API outage into "this post does
  // not exist", which is wrong and — because Google would eventually drop the URL —
  // expensive.
  const post = await getPost(slug);
  if (!post) notFound();

  return (
    <>
      <JsonLd data={articleJsonLd(post)} />
      <JsonLd
        data={breadcrumbJsonLd([
          { name: "Home", path: "/" },
          { name: "Writing", path: "/blog" },
          { name: post.title, path: `/blog/${post.slug}` },
        ])}
      />

      <ReadingProgress targetId="article-body" />

      <Section spacing="tight">
        <Container>
          <Link
            href="/blog"
            className /*
              `min-h-6 py-1` rather than a bare inline link. A 14px line box is
              ~17px tall, which fails WCAG 2.5.8 Target Size (Minimum) — the same
              failure found in the footer during Phase 2, reappearing here because
              a small text link is the default shape for a back link.
            */="inline-flex min-h-6 w-fit items-center gap-1.5 rounded py-1 text-sm text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
          >
            <ArrowLeft aria-hidden className="size-4" />
            All writing
          </Link>

          <header className="mt-8 flex max-w-3xl flex-col gap-4">
            <div className="flex flex-wrap items-center gap-2">
              {post.category && <Badge variant="brand">{post.category.name}</Badge>}
              {/*
                A tag matching the category is dropped. Categories and tags are
                independent taxonomies, so "Security" can legitimately be both —
                and rendering the same word twice in one row, once filled and once
                outlined, reads as a bug rather than as two facets.
              */}
              {post.tags
                .filter((tag) => tag.slug !== post.category?.slug)
                .map((tag) => (
                  <Badge key={tag.id} variant="outline">
                    {tag.name}
                  </Badge>
                ))}
            </div>

            <h1 className="text-balance text-3xl font-semibold leading-tight tracking-tight text-foreground sm:text-4xl">
              {post.title}
            </h1>

            <p className="text-pretty text-lg leading-relaxed text-muted-foreground">
              {post.excerpt}
            </p>

            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-subtle-foreground">
              <time dateTime={post.published_at}>{formatDate(post.published_at)}</time>
              <span aria-hidden>·</span>
              <span className="inline-flex items-center gap-1">
                <Clock className="size-3.5" aria-hidden />
                {post.reading_minutes} min read
              </span>
            </div>
          </header>

          <Divider className="my-10" />

          {/*
            The body and its table of contents render together inside one `use
            cache` boundary — see features/blog/article.tsx. Compiling MDX is
            uncached filesystem I/O, which Cache Components will not prerender
            outside a boundary, and streaming the article behind a Suspense
            fallback would be the wrong trade: the body is what the reader came for.
          */}
          <Article slug={post.slug} />

          <Divider className="my-14" />

          {/*
            Related posts and comments each stream independently. Both are extra
            round trips that must not hold up the article itself — which is the
            thing the reader came for and is already fully rendered above.
          */}
          <div className="flex max-w-3xl flex-col gap-14">
            <Suspense fallback={<RelatedSkeleton />}>
              <Related slug={post.slug} />
            </Suspense>

            <Suspense fallback={<Skeleton className="h-64 w-full rounded-xl" />}>
              <Comments slug={post.slug} />
            </Suspense>
          </div>
        </Container>
      </Section>
    </>
  );
}

async function Related({ slug }: { slug: string }) {
  const related = await getRelatedPosts(slug, 2);
  if (related.length === 0) return null;

  return (
    <section aria-labelledby="related-heading" className="flex flex-col gap-6">
      <h2
        id="related-heading"
        className="text-xl font-semibold tracking-tight text-foreground"
      >
        Related reading
      </h2>
      <ul className="grid grid-cols-1 gap-6 sm:grid-cols-2">
        {related.map((post) => (
          <Reveal as="li" key={post.id} className="flex">
            {/* h3, so the outline under the h2 above stays intact. */}
            <PostCard post={post} headingLevel="h3" />
          </Reveal>
        ))}
      </ul>
    </section>
  );
}

async function Comments({ slug }: { slug: string }) {
  const thread = await getComments(slug);
  return <CommentThread slug={slug} thread={thread} />;
}

function RelatedSkeleton() {
  return (
    <div className="flex flex-col gap-6">
      <Skeleton className="h-6 w-40" />
      <div className="grid grid-cols-1 gap-6 sm:grid-cols-2">
        <Skeleton className="h-48 w-full rounded-xl" />
        <Skeleton className="h-48 w-full rounded-xl" />
      </div>
    </div>
  );
}
