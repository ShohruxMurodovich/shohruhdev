import Link from "next/link";
import { Clock, MessageSquare } from "lucide-react";
import { Badge, Card } from "@/components/ui";
import { formatDate } from "@/lib/utils";
import type { PostCard as Post } from "@/lib/schemas";

/**
 * One article in a listing.
 *
 * A Server Component — nothing here is interactive. The whole card is a single
 * link rather than a card with a "read more" button: a 300px target is easier to
 * hit than a 90px one, and it means one tab stop per article instead of three.
 */
export function PostCard({
  post,
  headingLevel = "h2",
}: {
  post: Post;
  headingLevel?: "h2" | "h3";
}) {
  const Heading = headingLevel;

  return (
    <Card className="group relative flex w-full flex-col gap-4 p-6 transition-colors dur-fast hover:bg-card-hover">
      <div className="flex flex-wrap items-center gap-2">
        {post.category && <Badge variant="brand">{post.category.name}</Badge>}
        {post.featured && <Badge variant="outline">Featured</Badge>}
      </div>

      <div className="flex flex-col gap-2">
        <Heading className="text-balance text-lg font-semibold leading-snug tracking-tight text-foreground">
          {/*
            `after:absolute after:inset-0` stretches this link across the whole
            card. The alternative — wrapping the card in an <a> — would nest the
            tag links below inside it, which is invalid HTML and produces a
            genuinely broken tab order.
          */}
          <Link
            href={`/blog/${post.slug}`}
            className="outline-none after:absolute after:inset-0 after:rounded-xl group-focus-within:after:ring-2 group-focus-within:after:ring-ring"
          >
            {post.title}
          </Link>
        </Heading>

        <p className="line-clamp-3 text-pretty text-sm leading-relaxed text-muted-foreground">
          {post.excerpt}
        </p>
      </div>

      {post.tags.length > 0 && (
        <ul className="flex flex-wrap gap-1.5">
          {post.tags.slice(0, 4).map((tag) => (
            <li key={tag.id}>
              <span className="inline-flex items-center rounded-md border border-border px-2 py-0.5 text-2xs font-medium text-subtle-foreground">
                {tag.name}
              </span>
            </li>
          ))}
        </ul>
      )}

      <div className="mt-auto flex flex-wrap items-center gap-x-3 gap-y-1 pt-1 text-xs text-subtle-foreground">
        {/*
          <time> with a machine-readable datetime, so the date is unambiguous to a
          crawler regardless of how it is formatted for a reader.
        */}
        <time dateTime={post.published_at}>{formatDate(post.published_at)}</time>
        <span aria-hidden>·</span>
        <span className="inline-flex items-center gap-1">
          <Clock className="size-3.5" aria-hidden />
          {post.reading_minutes} min read
        </span>
        {post.comment_count > 0 && (
          <>
            <span aria-hidden>·</span>
            <span className="inline-flex items-center gap-1">
              <MessageSquare className="size-3.5" aria-hidden />
              {post.comment_count}
              <span className="sr-only">
                {post.comment_count === 1 ? "comment" : "comments"}
              </span>
            </span>
          </>
        )}
      </div>
    </Card>
  );
}
