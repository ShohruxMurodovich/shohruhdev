import { MessagesSquare } from "lucide-react";
import { Card } from "@/components/ui";
import { formatDate } from "@/lib/utils";
import { CommentForm } from "@/features/blog/comment-form";
import { Reply } from "@/features/blog/reply";
import type { Comment, CommentThread as Thread } from "@/lib/schemas";

/**
 * A post's discussion.
 *
 * A Server Component. The comments themselves ship as HTML with no JavaScript; the
 * form below is the only client boundary.
 *
 * Replies are rendered as a nested list rather than as a flat list with an
 * indentation class. The nesting is real information — "this answers that" — and a
 * screen reader announces a nested list as such, which a margin cannot convey.
 */
export function CommentThread({ slug, thread }: { slug: string; thread: Thread }) {
  return (
    <section aria-labelledby="comments-heading" className="flex flex-col gap-6">
      <h2
        id="comments-heading"
        className="flex items-center gap-2 text-xl font-semibold tracking-tight text-foreground"
      >
        <MessagesSquare className="size-5 text-brand-fg" aria-hidden />
        {thread.total === 0
          ? "Comments"
          : `${thread.total} ${thread.total === 1 ? "comment" : "comments"}`}
      </h2>

      {thread.comments.length > 0 && (
        <ul className="flex flex-col gap-5">
          {thread.comments.map((comment) => (
            <li key={comment.id}>
              <CommentItem comment={comment} />

              {comment.replies.length > 0 && (
                <ul className="mt-4 flex flex-col gap-4 border-l-2 border-border pl-4 sm:pl-6">
                  {comment.replies.map((reply) => (
                    <li key={reply.id}>
                      <CommentItem comment={reply} />
                    </li>
                  ))}
                </ul>
              )}

              {/*
                Reply is offered on ROOT comments only, which is what makes the
                one-level rule visible rather than something the reader discovers
                by being rejected. The API enforces it independently.
              */}
              {thread.enabled && <Reply postSlug={slug} parentId={comment.id} />}
            </li>
          ))}
        </ul>
      )}

      {thread.enabled ? (
        <Card className="p-5 sm:p-6">
          <h3 className="mb-4 text-base font-semibold text-foreground">
            {thread.total === 0 ? "Start the discussion" : "Add a comment"}
          </h3>
          <CommentForm postSlug={slug} />
        </Card>
      ) : (
        /*
          Closed comments still render the existing thread above. Turning comments
          off is a decision about NEW comments; erasing the conversations that
          already happened would be a different and much more destructive one.
        */
        <p className="text-sm text-muted-foreground">Comments are closed on this post.</p>
      )}
    </section>
  );
}

/** One comment. */
function CommentItem({ comment }: { comment: Comment }) {
  return (
    <article className="flex flex-col gap-2 rounded-lg border border-border bg-surface px-4 py-3">
      <header className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
        <p className="text-sm font-semibold text-foreground">
          {comment.website ? (
            <a
              href={comment.website}
              target="_blank"
              /*
                A commenter's URL is user-supplied, so `nofollow` and `ugc` go with
                the usual pair. Without them this site's authority is passed to
                whatever a commenter links to, which is the entire economic reason
                blog comment spam exists.
              */
              rel="noopener noreferrer nofollow ugc"
              className="rounded text-brand-fg outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
            >
              {comment.name}
              <span className="sr-only">(opens in a new tab)</span>
            </a>
          ) : (
            comment.name
          )}
        </p>
        <time dateTime={comment.created_at} className="text-xs text-subtle-foreground">
          {formatDate(comment.created_at)}
        </time>
      </header>

      {/*
        Plain text, deliberately.

        A comment body is the most hostile input on the site, and it is NOT run
        through the Markdown renderer. React escapes this string, so there is no
        parsing step to get wrong and no allowlist to keep current — losing the
        ability to write **bold** in a comment is a fair price. `whitespace-pre-line`
        keeps the author's paragraph breaks without interpreting anything.
      */}
      <p className="whitespace-pre-line text-sm leading-relaxed text-muted-foreground">
        {comment.body}
      </p>
    </article>
  );
}
