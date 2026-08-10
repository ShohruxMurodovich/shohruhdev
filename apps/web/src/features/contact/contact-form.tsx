"use client";

import { useActionState, useEffect, useId, useRef } from "react";
import { useFormStatus } from "react-dom";
import { AlertCircle, CheckCircle2, Send } from "lucide-react";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { submitContact, type ContactState } from "@/features/contact/actions";

const initialState: ContactState = { status: "idle" };

/**
 * The contact form.
 *
 * Built on `useActionState` over a Server Action rather than react-hook-form plus a
 * fetch. That choice buys progressive enhancement: React wires the action to the
 * form's native submit, so the form works with JavaScript disabled or still loading —
 * which for the only conversion path on the site is worth more than client-side
 * validation niceties.
 *
 * react-hook-form is still the right tool for the admin's long editing forms in Phase
 * 6, where the interaction is dense and there is no no-JS story to protect.
 */
export function ContactForm({ email }: { email?: string }) {
  const [state, formAction] = useActionState(submitContact, initialState);
  const formRef = useRef<HTMLFormElement>(null);
  const statusRef = useRef<HTMLDivElement>(null);

  /**
   * Reset the fields after a successful send, and move focus to the confirmation.
   *
   * The focus move is what makes the result perceivable to a screen-reader user: the
   * live region announces it, and focusing the region means a keyboard user's next Tab
   * starts from the message rather than back at the top of a now-empty form.
   *
   * Resetting also matters under Cache Components: routes are preserved with
   * `<Activity>` rather than unmounted, so without an explicit reset the submitted
   * values would still be sitting in the inputs on a later visit.
   */
  useEffect(() => {
    if (state.status !== "success") return;
    formRef.current?.reset();
    statusRef.current?.focus();
  }, [state.status]);

  return (
    <form ref={formRef} action={formAction} className="flex flex-col gap-5" noValidate>
      {/*
        The live region is rendered unconditionally, not only when there is a message.
        A region inserted into the DOM at the same moment its content appears is
        frequently missed by screen readers — the region has to already exist for the
        change to be announced.
      */}
      <div
        ref={statusRef}
        tabIndex={-1}
        role="status"
        aria-live="polite"
        className="outline-none"
      >
        {state.status === "success" && state.message && (
          <p className="flex items-start gap-2 rounded-lg border border-border bg-inset p-4 text-sm text-success">
            <CheckCircle2 aria-hidden className="mt-0.5 size-4 shrink-0" />
            {state.message}
          </p>
        )}
        {state.status === "error" && state.message && (
          <p className="flex items-start gap-2 rounded-lg border border-border bg-inset p-4 text-sm text-danger">
            <AlertCircle aria-hidden className="mt-0.5 size-4 shrink-0" />
            {state.message}
          </p>
        )}
      </div>

      <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
        <Field
          name="name"
          label="Name"
          required
          autoComplete="name"
          error={state.fieldErrors?.name}
        />
        <Field
          name="email"
          label="Email"
          type="email"
          required
          autoComplete="email"
          error={state.fieldErrors?.email}
        />
        <Field
          name="company"
          label="Company"
          optional
          autoComplete="organization"
          error={state.fieldErrors?.company}
        />
        <Field
          name="budget"
          label="Budget or scope"
          optional
          placeholder="Optional"
          error={state.fieldErrors?.budget}
        />
      </div>

      <Field name="subject" label="Subject" optional error={state.fieldErrors?.subject} />

      <Field
        name="message"
        label="Message"
        required
        multiline
        rows={6}
        error={state.fieldErrors?.message}
        hint="What are you building, and what do you need?"
      />

      {/*
        The honeypot.

        Positioned off-screen rather than `display: none` or `hidden`: some bots skip
        fields that are obviously hidden, while an off-screen field looks real to a
        naive form-filler. `tabIndex={-1}` and `aria-hidden` keep it out of the way of
        keyboard and screen-reader users, and autoComplete="off" stops a password
        manager filling it and locking a real visitor out of the form.
      */}
      <div className="absolute -left-[9999px] top-0" aria-hidden>
        <label htmlFor="contact-website">Website</label>
        <input
          id="contact-website"
          type="text"
          name="website"
          tabIndex={-1}
          autoComplete="off"
        />
      </div>

      <div className="flex flex-wrap items-center gap-4">
        <SubmitButton />
        {email && (
          <p className="text-sm text-subtle-foreground">
            or email{" "}
            <a
              href={`mailto:${email}`}
              className="rounded text-brand-fg outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
            >
              {email}
            </a>
          </p>
        )}
      </div>
    </form>
  );
}

/**
 * The submit button.
 *
 * A separate component because `useFormStatus` only reports the pending state of the
 * form it is rendered INSIDE — called in the parent it would always return false, which
 * is the most common mistake with this hook.
 */
function SubmitButton() {
  const { pending } = useFormStatus();

  return (
    <Button
      type="submit"
      variant="primary"
      size="lg"
      disabled={pending}
      // aria-busy tells assistive technology the control is working. Disabling alone
      // communicates "unavailable", not "in progress".
      aria-busy={pending}
    >
      {pending ? "Sending…" : "Send message"}
      {!pending && <Send aria-hidden />}
    </Button>
  );
}

/**
 * One labelled field.
 *
 * The error wiring is the part worth getting right: `aria-invalid` marks the control,
 * `aria-describedby` points at the message, and the message has an id derived from
 * useId so several instances of this form on one page cannot collide. Colour alone
 * would not communicate the error state — the border, the icon and the text all change.
 */
function Field({
  name,
  label,
  type = "text",
  required = false,
  optional = false,
  multiline = false,
  rows,
  placeholder,
  autoComplete,
  hint,
  error,
}: {
  name: string;
  label: string;
  type?: string;
  required?: boolean;
  optional?: boolean;
  multiline?: boolean;
  rows?: number;
  placeholder?: string;
  autoComplete?: string;
  hint?: string;
  error?: string;
}) {
  const id = useId();
  const errorId = `${id}-error`;
  const hintId = `${id}-hint`;

  const describedBy =
    [error ? errorId : null, hint ? hintId : null].filter(Boolean).join(" ") || undefined;

  const controlClasses = cn(
    "w-full rounded-lg border bg-inset px-3 py-2.5 text-sm text-foreground",
    "placeholder:text-subtle-foreground",
    "outline-none transition-[border-color,box-shadow]",
    "focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/40",
    error ? "border-danger" : "border-border-control",
  );

  return (
    <div className={cn("flex flex-col gap-1.5", multiline && "sm:col-span-2")}>
      <label htmlFor={id} className="text-sm font-medium text-foreground">
        {label}
        {required && (
          <>
            {/* The asterisk is decorative; "required" is what gets announced. */}
            <span aria-hidden className="ml-0.5 text-danger">
              *
            </span>
            <span className="sr-only"> (required)</span>
          </>
        )}
        {optional && (
          <span className="ml-1.5 text-xs font-normal text-subtle-foreground">
            optional
          </span>
        )}
      </label>

      {multiline ? (
        <textarea
          id={id}
          name={name}
          rows={rows}
          required={required}
          placeholder={placeholder}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          className={cn(controlClasses, "resize-y")}
        />
      ) : (
        <input
          id={id}
          name={name}
          type={type}
          required={required}
          placeholder={placeholder}
          autoComplete={autoComplete}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          className={controlClasses}
        />
      )}

      {hint && !error && (
        <p id={hintId} className="text-xs text-subtle-foreground">
          {hint}
        </p>
      )}
      {error && (
        <p id={errorId} className="flex items-center gap-1.5 text-xs text-danger">
          <AlertCircle aria-hidden className="size-3.5" />
          {error}
        </p>
      )}
    </div>
  );
}
