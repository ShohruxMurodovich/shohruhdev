import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { Container, Section, SectionHeading } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import { PostCard } from "@/features/blog/post-card";
import type { PostCard as Post } from "@/lib/schemas";

/**
 * The landing page's writing section.
 *
 * Renders nothing at all when there are no posts, rather than an empty state. The
 * same rule the certificates and testimonials sections follow: a section announcing
 * that it has no content is worse than its absence, because it draws attention to
 * the gap.
 */
export function LatestWriting({ posts }: { posts: Post[] }) {
  if (posts.length === 0) return null;

  return (
    <Section labelledBy="writing-heading" className="bg-surface">
      <Container>
        <div className="flex flex-col gap-10">
          <div className="flex flex-wrap items-end justify-between gap-4">
            <SectionHeading
              id="writing-heading"
              eyebrow="Writing"
              title="Notes from the build"
              description="Things that were harder than they looked, written down while the details were still fresh."
            />

            <Link
              href="/blog"
              className="group inline-flex min-h-6 items-center gap-1.5 rounded text-sm font-medium text-brand-fg outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              All writing
              <ArrowRight
                aria-hidden
                className="size-4 transition-transform dur-fast group-hover:translate-x-0.5"
              />
            </Link>
          </div>

          <ul className="grid grid-cols-1 gap-6 md:grid-cols-3">
            {posts.map((post, index) => (
              <Reveal
                as="li"
                key={post.id}
                delay={Math.min(index, 3) * 60}
                className="flex"
              >
                {/*
                  h3, because the section's own heading is the h2 here. Reusing
                  the card's default h2 would put two h2s at the same level in the
                  landing page's outline.
                */}
                <PostCard post={post} headingLevel="h3" />
              </Reveal>
            ))}
          </ul>
        </div>
      </Container>
    </Section>
  );
}
