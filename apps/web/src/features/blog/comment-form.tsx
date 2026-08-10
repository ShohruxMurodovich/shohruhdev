"use client";

import { useActionState, useEffect, useId, useRef } from "react";
import { useFormStatus } from "react-dom";
import { AlertCircle, CheckCircle2, MessageSquarePlus } from "lucide-react";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { submitComment, type CommentState } from "@/features/blog/actions";

const initialState: CommentState = { status: "idle" };

/**
 * The comment form.
 *
 * `useActionState` over a Server Action, matching the contact form: React wires the
 * action to the form's native submit, so it works with JavaScript disabled or still
 * loading. For a comment box that is less critical than it is for the contact form,
 * but the machinery is identical and the consistency is worth more than the saving.
 */
export function CommentForm({
  postSlug,
  parentId,
  onDone,
}: {
  postSlug: string;
  /** Set when replying, which turns this into a threaded reply form. */
  parentId?: string;
  /** Called after a successful reply, so the parent can collapse the form. */
  onDone?: () => void;
}) {
  const [state, formAction] = useActionState(submitComment, initialState);
  const formRef = useRef<HTMLFormElement>(null);
  const statusRef = useRef<HTMLDivElement>(null);
  const fieldId = useId();

  /**
   * Reset the fields after a successful submission and move focus to the
   * confirmation.
   *
   * The focus move is what makes the result perceivable to a screen-reader user:
   * the live region announces it, and focusing the region means the next Tab
   * starts from the message rather than back at the top of a now-empty form.
   *
   * The reset also matters under Cache Components, where routes are preserved with
   * `<Activity>` rather than unmounted — without it the submitted text would still
   * be in the textarea on a later visit.
   */
  useEffect(() => {
    if (state.status !== "success") return;
    formRef.current?.reset();
    statusRef.current?.focus();
    onDone?.();
  }, [state.status, onDone]);

  return (
    <form ref={formRef} action={formAction} className="flex flex-col gap-4" noValidate>
      <input type="hidden" name="post_slug" value={postSlug} />
      {parentId && <input type="hidden" name="parent_id" value={parentId} />}

      {/*
        The live region exists unconditionally rather than being inserted with its
        content. A region added to the DOM at the same moment it gains text is
        frequently missed by screen readers — it has to already be there for the
        change to be announced.
      */}
      <div
        ref={statusRef}
        tabIndex={-1}
        role="status"
        aria-live="polite"
        className={cn(
          "rounded-lg border px-4 py-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring",
          state.status === "idle" && "hidden",
          state.status === "success" && "border-success-text/40 bg-success-text/5",
          state.status === "error" && "border-danger-text/40 bg-danger-text/5",
        )}
      >
        {state.status !== "idle" && state.message && (
          <span className="flex items-start gap-2">
            {state.status === "success" ? (
              <CheckCircle2
                className="mt-0.5 size-4 shrink-0 text-success-text"
                aria-hidden
              />
            ) : (
              <AlertCircle
                className="mt-0.5 size-4 shrink-0 text-danger-text"
                aria-hidden
              />
            )}
            <span className="text-foreground">{state.message}</span>
          </span>
        )}
      </div>

      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          id={`${fieldId}-name`}
          name="name"
          label="Name"
          required
          autoComplete="name"
          error={state.fieldErrors?.name}
        />
        <Field
          id={`${fieldId}-email`}
          name="email"
          type="email"
          label="Email"
          autoComplete="email"
          // Stated on the label, not in a tooltip. "Will my address be published"
          // is the single most common reason someone abandons a comment form.
          hint="Optional. Never published."
          error={state.fieldErrors?.email}
        />
      </div>

      <Field
        id={`${fieldId}-website`}
        name="website"
        label="Website"
        autoComplete="url"
        hint="Optional."
        error={state.fieldErrors?.website}
      />

      <div className="flex flex-col gap-1.5">
        <label
          htmlFor={`${fieldId}-body`}
          className="text-sm font-medium text-foreground"
        >
          Comment <span className="text-danger-text">*</span>
        </label>
        <textarea
          id={`${fieldId}-body`}
          name="body"
          rows={5}
          required
          aria-describedby={state.fieldErrors?.body ? `${fieldId}-body-error` : undefined}
          aria-invalid={state.fieldErrors?.body ? true : undefined}
          className={cn(
            "w-full rounded-lg border bg-surface px-3 py-2 text-sm text-foreground",
            "placeholder:text-subtle-foreground",
            "outline-none focus-visible:ring-2 focus-visible:ring-ring",
            state.fieldErrors?.body ? "border-danger-text" : "border-border-control",
          )}
        />
        {state.fieldErrors?.body && (
          <p id={`${fieldId}-body-error`} className="text-xs text-danger-text">
            {state.fieldErrors.body}
          </p>
        )}
      </div>

      {/*
        The honeypot. Hidden from humans by position rather than `display:none` —
        some bots skip fields that are display:none. `tabIndex={-1}` and
        `aria-hidden` keep it out of the keyboard order and the accessibility tree,
        so no real visitor can reach it by accident.

        Named `subject`, not `honeypot`: a comment has no subject, so the field is
        plausible to a bot and invisible to everyone else. It cannot reuse the
        contact form's `website` trap, because a comment form has a legitimate
        website field.
      */}
      <div className="absolute left-[-9999px] h-0 w-0 overflow-hidden" aria-hidden>
        <label htmlFor={`${fieldId}-subject`}>Subject</label>
        <input
          id={`${fieldId}-subject`}
          type="text"
          name="subject"
          tabIndex={-1}
          autoComplete="off"
        />
      </div>

      <div className="flex items-center gap-3">
        <SubmitButton isReply={Boolean(parentId)} />
        <p className="text-xs text-subtle-foreground">
          Comments are reviewed before they appear.
        </p>
      </div>
    </form>
  );
}

/**
 * The submit button, split into its own component.
 *
 * `useFormStatus` only reports the status of the form ABOVE it in the tree, so it
 * has to be read from a child of the <form> — reading it in the form component
 * itself always returns pending: false.
 */
function SubmitButton({ isReply }: { isReply: boolean }) {
  const { pending } = useFormStatus();

  return (
    <Button type="submit" disabled={pending}>
      <MessageSquarePlus aria-hidden />
      {pending ? "Posting…" : isReply ? "Post reply" : "Post comment"}
    </Button>
  );
}

/** One labelled text input with an optional hint and error. */
function Field({
  id,
  name,
  label,
  type = "text",
  required,
  autoComplete,
  hint,
  error,
}: {
  id: string;
  name: string;
  label: string;
  type?: string;
  required?: boolean;
  autoComplete?: string;
  hint?: string;
  error?: string;
}) {
  const describedBy = [hint && `${id}-hint`, error && `${id}-error`]
    .filter(Boolean)
    .join(" ");

  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-sm font-medium text-foreground">
        {label}
        {required && <span className="text-danger-text"> *</span>}
        {hint && (
          <span id={`${id}-hint`} className="ml-2 font-normal text-subtle-foreground">
            {hint}
          </span>
        )}
      </label>
      <input
        id={id}
        name={name}
        type={type}
        required={required}
        autoComplete={autoComplete}
        aria-describedby={describedBy || undefined}
        aria-invalid={error ? true : undefined}
        className={cn(
          "h-10 w-full rounded-lg border bg-surface px-3 text-sm text-foreground",
          "placeholder:text-subtle-foreground",
          "outline-none focus-visible:ring-2 focus-visible:ring-ring",
          error ? "border-danger-text" : "border-border-control",
        )}
      />
      {error && (
        <p id={`${id}-error`} className="text-xs text-danger-text">
          {error}
        </p>
      )}
    </div>
  );
}
