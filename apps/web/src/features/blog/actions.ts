"use server";

import { revalidateTag } from "next/cache";
import { apiPost, ApiError } from "@/lib/api/client";
import {
  commentAcceptedSchema,
  commentFormSchema,
  type CommentFormValues,
} from "@/lib/schemas";

/**
 * The comment-form Server Action.
 *
 * A Server Action rather than a client fetch, for the same three reasons as the
 * contact form: the browser never learns the API's address, the form works without
 * JavaScript, and Next's action endpoint carries its own origin check, which is
 * CSRF protection this form would otherwise have to implement.
 */

export type CommentState = {
  status: "idle" | "success" | "error";
  message?: string;
  fieldErrors?: Partial<Record<keyof CommentFormValues, string>>;
};

/**
 * The confirmation shown after a successful submission.
 *
 * It says the comment is awaiting review rather than implying it is live. A visitor
 * told "posted" who then does not see their comment will submit it again — usually
 * three times, all of which land in the queue.
 */
const pendingMessage =
  "Thanks — your comment is awaiting review and will appear once it's approved.";

export async function submitComment(
  _previous: CommentState,
  formData: FormData,
): Promise<CommentState> {
  /**
   * The slug comes from a hidden field rather than being bound into the action.
   *
   * It is not a trust decision either way: the API resolves the slug itself and
   * refuses a comment on a post that is not public, so the worst a tampered value
   * can do is file a comment against a different published article — visible in
   * the moderation queue, and rejected there.
   */
  const slug = str(formData.get("post_slug"));
  if (!slug) {
    return { status: "error", message: "Something went wrong. Please reload the page." };
  }

  const raw = {
    name: str(formData.get("name")),
    email: str(formData.get("email")),
    website: str(formData.get("website")),
    body: str(formData.get("body")),
    parent_id: str(formData.get("parent_id")),
    subject: str(formData.get("subject")),
  };

  const parsed = commentFormSchema.safeParse(raw);
  if (!parsed.success) {
    const fieldErrors: CommentState["fieldErrors"] = {};
    for (const issue of parsed.error.issues) {
      const field = issue.path[0];
      if (typeof field === "string" && !(field in fieldErrors)) {
        // First error per field only. Three messages under one input is noise.
        fieldErrors[field as keyof CommentFormValues] = issue.message;
      }
    }
    return {
      status: "error",
      message: "Please check the highlighted fields.",
      fieldErrors,
    };
  }

  /**
   * The honeypot, checked before the API call. Returns SUCCESS, not an error —
   * telling the bot's author which field is the trap means they stop filling it.
   */
  if (parsed.data.subject) {
    return { status: "success", message: pendingMessage };
  }

  try {
    const response = await apiPost(
      `/posts/${encodeURIComponent(slug)}/comments`,
      {
        name: parsed.data.name,
        email: parsed.data.email ?? "",
        website: parsed.data.website ?? "",
        body: parsed.data.body,
        parent_id: parsed.data.parent_id ?? "",
      },
      commentAcceptedSchema,
    );

    /**
     * The thread cache is invalidated even though nothing is visible yet.
     *
     * The comment is pending, so the rendered thread has not changed — but the
     * moderator may well approve it within the cache's lifetime, and an entry
     * written a moment before that approval would hide it for the rest of the
     * window. Marking it stale now costs one background re-fetch and removes the
     * race.
     *
     * `"max"` gives stale-while-revalidate: the next visitor is served the
     * existing thread instantly while a fresh copy loads behind them. The
     * alternative — `updateTag`, which invalidates immediately and blocks — is for
     * a write the author must see reflected on their next render, and a comment
     * awaiting moderation is precisely the opposite of that.
     *
     * The two-argument form is required in Next 16; the single-argument version is
     * deprecated and expires the entry immediately, making the next request a
     * blocking cache miss.
     */
    revalidateTag(`comments:${slug}`, "max");

    return { status: "success", message: response.message };
  } catch (error) {
    if (error instanceof ApiError) {
      if (error.isValidation && error.details.length > 0) {
        const fieldErrors: CommentState["fieldErrors"] = {};
        for (const detail of error.details) {
          fieldErrors[detail.field as keyof CommentFormValues] = detail.message;
        }
        return { status: "error", message: error.message, fieldErrors };
      }

      if (error.isRateLimited) {
        return {
          status: "error",
          message:
            "You've posted several comments recently. Please give it a little while before adding another.",
        };
      }

      if (error.isForbidden) {
        // The comments_enabled flag was turned off between the page render and
        // the submission. Rare, but the alternative is a generic "something went
        // wrong" for a state with a perfectly clear explanation.
        return {
          status: "error",
          message: "Comments have just been closed on this post.",
        };
      }

      if (error.isNotFound) {
        return {
          status: "error",
          message: "That post is no longer available for comments.",
        };
      }

      // The request ID is the point: the API logged the same value, so a visitor
      // who reports "it failed" with that string turns an unreproducible bug into
      // one grep. The underlying error text is not shown — it can carry internal
      // hostnames and schema detail.
      return {
        status: "error",
        message: error.requestId
          ? `Something went wrong posting your comment — reference ${error.requestId}.`
          : "Something went wrong posting your comment. Please try again.",
      };
    }

    // A non-ApiError is a bug in this action rather than a rejected request.
    // Rethrown so it reaches the error boundary and the logs instead of being
    // reported to the visitor as their mistake.
    throw error;
  }
}

/** FormData values are `string | File`; only strings are expected here. */
function str(value: FormDataEntryValue | null): string {
  return typeof value === "string" ? value : "";
}
