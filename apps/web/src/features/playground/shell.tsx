"use client";

import { useCallback, useEffect, useId, useRef, useState } from "react";
import { AlertCircle, Check, Copy, Download } from "lucide-react";
import { cn } from "@/lib/utils";

/**
 * Shared primitives for the playground tools.
 *
 * Thirteen tools with thirteen slightly different copy buttons is thirteen chances
 * to forget the clipboard rejection path or the accessible name. These are the
 * pieces every tool reaches for; anything tool-specific stays in the tool.
 */

// ---------------------------------------------------------------------------
// layout
// ---------------------------------------------------------------------------

/** A labelled panel — the unit every tool is built from. */
export function Panel({
  title,
  actions,
  children,
  className,
}: {
  title: string;
  actions?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <section className={cn("flex min-w-0 flex-col gap-2", className)}>
      <div className="flex min-h-8 items-center justify-between gap-3">
        <h2 className="text-xs font-semibold uppercase tracking-wider text-subtle-foreground">
          {title}
        </h2>
        {actions && <div className="flex items-center gap-1.5">{actions}</div>}
      </div>
      {children}
    </section>
  );
}

/** Two panels side by side above `lg`, stacked below. */
export function SplitPane({ children }: { children: React.ReactNode }) {
  return <div className="grid gap-6 lg:grid-cols-2">{children}</div>;
}

// ---------------------------------------------------------------------------
// inputs
// ---------------------------------------------------------------------------

const fieldClass =
  "w-full rounded-lg border border-border-control bg-surface px-3 py-2 text-sm text-foreground " +
  "placeholder:text-subtle-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring";

/** A monospace textarea, for anything the visitor pastes. */
export function CodeArea({
  value,
  onChange,
  placeholder,
  label,
  rows = 12,
  readOnly,
  invalid,
  className,
}: {
  value: string;
  onChange?: (value: string) => void;
  placeholder?: string;
  /** Required: an unlabelled textarea is announced as "edit text, blank". */
  label: string;
  rows?: number;
  readOnly?: boolean;
  invalid?: boolean;
  className?: string;
}) {
  return (
    <textarea
      value={value}
      onChange={onChange ? (event) => onChange(event.target.value) : undefined}
      placeholder={placeholder}
      rows={rows}
      readOnly={readOnly}
      aria-label={label}
      aria-invalid={invalid || undefined}
      spellCheck={false}
      // Off for all three: this is code, not prose, and a browser capitalising the
      // first letter of a JSON key or "correcting" a regex is actively harmful.
      autoCapitalize="off"
      autoCorrect="off"
      autoComplete="off"
      className={cn(
        fieldClass,
        "resize-y font-mono leading-relaxed",
        // Tabs render as 8 columns by default, which makes indented JSON look
        // wrong next to the 2-space output the formatter produces.
        "[tab-size:2]",
        invalid && "border-danger-text",
        readOnly && "bg-inset text-muted-foreground",
        className,
      )}
    />
  );
}

/** A single-line field with a label above it. */
export function Field({
  label,
  value,
  onChange,
  placeholder,
  mono = true,
  type = "text",
  hint,
  invalid,
  className,
}: {
  label: string;
  value: string;
  onChange?: (value: string) => void;
  placeholder?: string;
  mono?: boolean;
  type?: string;
  hint?: string;
  invalid?: boolean;
  className?: string;
}) {
  const id = useId();
  return (
    <div className={cn("flex min-w-0 flex-col gap-1.5", className)}>
      <label htmlFor={id} className="text-xs font-medium text-muted-foreground">
        {label}
        {hint && <span className="ml-2 text-subtle-foreground">{hint}</span>}
      </label>
      <input
        id={id}
        type={type}
        value={value}
        onChange={onChange ? (event) => onChange(event.target.value) : undefined}
        placeholder={placeholder}
        readOnly={!onChange}
        spellCheck={false}
        autoCapitalize="off"
        autoCorrect="off"
        autoComplete="off"
        aria-invalid={invalid || undefined}
        className={cn(
          fieldClass,
          "h-10 py-0",
          mono && "font-mono",
          invalid && "border-danger-text",
          !onChange && "bg-inset text-muted-foreground",
        )}
      />
    </div>
  );
}

/** A labelled select. */
export function Select<T extends string>({
  label,
  value,
  onChange,
  options,
  className,
}: {
  label: string;
  value: T;
  onChange: (value: T) => void;
  options: { value: T; label: string }[];
  className?: string;
}) {
  const id = useId();
  return (
    <div className={cn("flex flex-col gap-1.5", className)}>
      <label htmlFor={id} className="text-xs font-medium text-muted-foreground">
        {label}
      </label>
      <select
        id={id}
        value={value}
        onChange={(event) => onChange(event.target.value as T)}
        className={cn(fieldClass, "h-10 py-0")}
      >
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
    </div>
  );
}

/** A checkbox with its label, sized to clear the 24px target minimum. */
export function Toggle({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}) {
  const id = useId();
  return (
    // The LABEL is the target, not just the box: `flex min-h-6` makes the whole
    // row clickable and clears WCAG 2.5.8, which a bare 16px checkbox does not.
    <label
      htmlFor={id}
      className="inline-flex min-h-6 cursor-pointer items-center gap-2 text-sm text-muted-foreground"
    >
      <input
        id={id}
        type="checkbox"
        checked={checked}
        onChange={(event) => onChange(event.target.checked)}
        className="size-4 accent-brand outline-none focus-visible:ring-2 focus-visible:ring-ring"
      />
      {label}
    </label>
  );
}

/** A numeric field with explicit bounds. */
export function NumberField({
  label,
  value,
  onChange,
  min,
  max,
  className,
}: {
  label: string;
  value: number;
  onChange: (value: number) => void;
  min: number;
  max: number;
  className?: string;
}) {
  const id = useId();
  return (
    <div className={cn("flex flex-col gap-1.5", className)}>
      <label htmlFor={id} className="text-xs font-medium text-muted-foreground">
        {label}
      </label>
      <input
        id={id}
        type="number"
        value={value}
        min={min}
        max={max}
        onChange={(event) => {
          const next = Number.parseInt(event.target.value, 10);
          // Clamped rather than rejected. `type=number` still lets a paste or the
          // keyboard produce anything, and a NaN reaching a generator loop is an
          // infinite loop rather than a validation message.
          if (!Number.isFinite(next)) return;
          onChange(Math.min(Math.max(next, min), max));
        }}
        className={cn(fieldClass, "h-10 py-0 font-mono")}
      />
    </div>
  );
}

// ---------------------------------------------------------------------------
// actions
// ---------------------------------------------------------------------------

/**
 * A copy-to-clipboard button.
 *
 * The accessible name changes with the state, so a screen reader announces the
 * outcome. No `aria-live` — the button is focused when pressed, and a focused
 * element whose name changes is re-announced without one.
 */
export function CopyButton({
  value,
  label = "Copy",
  disabled,
}: {
  value: string;
  label?: string;
  disabled?: boolean;
}) {
  const [copied, setCopied] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);

  useEffect(() => () => clearTimeout(timer.current), []);

  const copy = useCallback(async () => {
    if (!value) return;
    try {
      await navigator.clipboard.writeText(value);
    } catch {
      // The Clipboard API rejects without a secure context or a user gesture, and
      // in Safari when permission is refused. Swallowed: the text is selectable by
      // hand, and an error toast for a convenience button is worse than silence.
      return;
    }
    setCopied(true);
    clearTimeout(timer.current);
    timer.current = setTimeout(() => setCopied(false), 1600);
  }, [value]);

  return (
    <button
      type="button"
      onClick={copy}
      disabled={disabled || !value}
      aria-label={copied ? `${label}: copied` : label}
      className={cn(
        "inline-flex min-h-6 items-center gap-1.5 rounded-md border border-border px-2 py-1",
        "text-xs font-medium text-muted-foreground transition-colors dur-fast",
        "hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring",
        "disabled:cursor-not-allowed disabled:opacity-50",
      )}
    >
      {copied ? (
        <Check className="size-3.5 text-success-text" aria-hidden />
      ) : (
        <Copy className="size-3.5" aria-hidden />
      )}
      {copied ? "Copied" : label}
    </button>
  );
}

/**
 * Download a string as a file.
 *
 * Uses a Blob and an object URL rather than a `data:` URI: data URIs are capped at
 * a few megabytes in some browsers, and the cap is silent truncation rather than an
 * error. The URL is revoked immediately after the click, because an unrevoked
 * object URL pins its Blob in memory for the life of the document.
 */
export function DownloadButton({
  value,
  filename,
  mimeType = "text/plain",
  label = "Download",
}: {
  value: string;
  filename: string;
  mimeType?: string;
  label?: string;
}) {
  const download = useCallback(() => {
    if (!value) return;
    const url = URL.createObjectURL(new Blob([value], { type: mimeType }));
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = filename;
    anchor.click();
    URL.revokeObjectURL(url);
  }, [value, filename, mimeType]);

  return (
    <button
      type="button"
      onClick={download}
      disabled={!value}
      className={cn(
        "inline-flex min-h-6 items-center gap-1.5 rounded-md border border-border px-2 py-1",
        "text-xs font-medium text-muted-foreground transition-colors dur-fast",
        "hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring",
        "disabled:cursor-not-allowed disabled:opacity-50",
      )}
    >
      <Download className="size-3.5" aria-hidden />
      {label}
    </button>
  );
}

// ---------------------------------------------------------------------------
// feedback
// ---------------------------------------------------------------------------

/**
 * An error message.
 *
 * `role="alert"` rather than a live region, because these appear in response to a
 * direct action and should interrupt. The container renders unconditionally in the
 * caller's tree where possible — a role="alert" inserted at the same moment it gains
 * text is frequently missed.
 */
export function ErrorNote({ children }: { children: React.ReactNode }) {
  return (
    <p
      role="alert"
      className="flex items-start gap-2 rounded-lg border border-danger-text/40 bg-danger-text/5 px-3 py-2 text-sm text-foreground"
    >
      <AlertCircle className="mt-0.5 size-4 shrink-0 text-danger-text" aria-hidden />
      <span className="min-w-0 break-words">{children}</span>
    </p>
  );
}

/** A neutral explanatory note. */
export function Note({ children }: { children: React.ReactNode }) {
  return (
    <p className="rounded-lg border border-border bg-surface px-3 py-2 text-sm leading-relaxed text-muted-foreground">
      {children}
    </p>
  );
}

/** A label/value row, for decoded output. */
export function Row({
  label,
  value,
  mono = true,
  tone = "default",
}: {
  label: string;
  value: React.ReactNode;
  mono?: boolean;
  tone?: "default" | "success" | "warning" | "danger";
}) {
  return (
    <div className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-border py-1.5 last:border-b-0">
      <dt className="w-32 shrink-0 text-xs text-subtle-foreground">{label}</dt>
      <dd
        className={cn(
          "min-w-0 flex-1 break-words text-sm",
          mono && "font-mono",
          tone === "default" && "text-foreground",
          tone === "success" && "text-success-text",
          tone === "warning" && "text-warning-text",
          tone === "danger" && "text-danger-text",
        )}
      >
        {value}
      </dd>
    </div>
  );
}

/** A row of buttons under a tool's controls. */
export function Actions({ children }: { children: React.ReactNode }) {
  return <div className="flex flex-wrap items-end gap-2">{children}</div>;
}
