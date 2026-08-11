"use client";

import * as React from "react";
import { Eye, LoaderCircle, PenLine } from "lucide-react";

import { hastToReact } from "@/lib/content/hast-to-react";
import { cn } from "@/lib/utils";

import { previewMarkdown } from "../actions";
import { inputClass } from "./fields";

/**
 * A Markdown editor with a preview rendered by the site's own pipeline.
 *
 * The two tabs are "Write" and "Preview", and Preview is not a lookalike: it
 * calls `previewMarkdown`, which runs `renderMarkdown` — the same sanitising,
 * Shiki-highlighting function the published page uses. What is on screen is what
 * will ship.
 */

/**
 * How long to wait after the last keystroke before rendering.
 *
 * The preview costs a round trip and a Shiki pass. Rendering per keystroke would
 * queue a request behind every character; 400ms is past the gap between keys in
 * ordinary typing, so it fires once when somebody stops.
 */
const previewDebounceMs = 400;

export function MarkdownField({
  id,
  value,
  onChange,
  onBlur,
  disabled,
  invalid,
  describedBy,
}: {
  id: string;
  value: string;
  onChange: (next: string) => void;
  onBlur: () => void;
  disabled?: boolean;
  invalid?: boolean;
  describedBy?: string;
}) {
  const [tab, setTab] = React.useState<"write" | "preview">("write");
  const [preview, setPreview] = React.useState<React.ReactNode>(null);
  const [rendering, setRendering] = React.useState(false);
  const [failed, setFailed] = React.useState(false);

  /*
   Render when the preview tab is open and the text settles.

   Keyed on both, so switching to Preview renders immediately with whatever is
   there, and editing while Preview is open re-renders — but nothing is rendered
   at all while the Write tab is showing, which is most of the time.
  */
  React.useEffect(() => {
    if (tab !== "preview") return;

    let cancelled = false;

    const timer = setTimeout(() => {
      void (async () => {
        // Inside the timeout, not in the effect body: a synchronous setState
        // during an effect is an extra render before anything is painted, and
        // for a 400ms debounce it would flash "Rendering…" on every keystroke.
        if (cancelled) return;
        setRendering(true);
        setFailed(false);
        try {
          const tree = await previewMarkdown(value);
          // The server sanitised it; this maps tag names to the same prose
          // components the published article uses.
          if (!cancelled) setPreview(tree ? hastToReact(tree) : null);
        } catch {
          // A failed preview must not lose the draft or block saving. The
          // message says the preview failed, and the Write tab is untouched.
          if (!cancelled) setFailed(true);
        } finally {
          if (!cancelled) setRendering(false);
        }
      })();
    }, previewDebounceMs);

    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [tab, value]);

  return (
    <div className="space-y-2">
      {/*
        A tablist, wired properly. Two buttons that swap a panel are a tab
        interface whether or not they are labelled as one, and without the roles
        a screen reader announces two unrelated buttons and a region that changes
        for no stated reason.
      */}
      <div role="tablist" aria-label="Editor mode" className="flex gap-1">
        <TabButton
          active={tab === "write"}
          onClick={() => setTab("write")}
          controls={`${id}-write`}
          icon={PenLine}
          label="Write"
        />
        <TabButton
          active={tab === "preview"}
          onClick={() => setTab("preview")}
          controls={`${id}-preview`}
          icon={Eye}
          label="Preview"
        />
        <p className="ml-auto self-center text-xs text-muted-foreground">
          Markdown · GFM tables and task lists
        </p>
      </div>

      <div
        role="tabpanel"
        id={`${id}-write`}
        hidden={tab !== "write"}
        // tabIndex on the panel so a keyboard user can move from the tab into the
        // panel's content rather than tabbing past it.
        tabIndex={tab === "write" ? 0 : -1}
      >
        <textarea
          id={id}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onBlur={onBlur}
          disabled={disabled}
          rows={18}
          spellCheck
          aria-invalid={invalid || undefined}
          aria-describedby={describedBy}
          className={cn(inputClass, "resize-y font-mono text-[13px] leading-relaxed")}
        />
      </div>

      <div
        role="tabpanel"
        id={`${id}-preview`}
        hidden={tab !== "preview"}
        tabIndex={tab === "preview" ? 0 : -1}
        className={cn(
          "min-h-64 rounded-lg border border-border bg-card p-4",
          // The same prose styles the article body uses, so spacing and type
          // scale match the published page rather than approximating it.
          "prose-admin",
        )}
      >
        {failed ? (
          <p role="alert" className="text-sm text-danger-fg">
            The preview could not be rendered. Your draft is unaffected.
          </p>
        ) : rendering && !preview ? (
          <p className="flex items-center gap-2 text-sm text-muted-foreground">
            <LoaderCircle className="size-4 animate-spin" aria-hidden="true" />
            <span aria-live="polite">Rendering…</span>
          </p>
        ) : preview ? (
          // aria-busy while a re-render is in flight, so the stale preview is not
          // announced as current.
          <div aria-busy={rendering || undefined}>{preview}</div>
        ) : (
          <p className="text-sm text-muted-foreground">Nothing to preview yet.</p>
        )}
      </div>
    </div>
  );
}

function TabButton({
  active,
  onClick,
  controls,
  icon: Icon,
  label,
}: {
  active: boolean;
  onClick: () => void;
  controls: string;
  icon: React.ComponentType<{ className?: string; "aria-hidden"?: boolean }>;
  label: string;
}) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      aria-controls={controls}
      onClick={onClick}
      className={cn(
        "flex items-center gap-1.5 rounded-md px-2.5 py-1.5 text-xs font-medium",
        "transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
        active
          ? "bg-accent text-foreground"
          : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
      )}
    >
      <Icon className="size-3.5" aria-hidden />
      {label}
    </button>
  );
}
