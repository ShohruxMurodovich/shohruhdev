"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Check, Copy } from "lucide-react";
import { cn } from "@/lib/utils";

/**
 * A code fence with a copy button.
 *
 * The one client component in the article body. Everything else — the
 * highlighting, the prose, the table of contents — is rendered on the server and
 * ships no JavaScript.
 *
 * The text is read from the DOM through a ref rather than reconstructed from
 * React children. Shiki's output is a tree of spans several levels deep, one per
 * token, so walking children to rebuild the source means reimplementing text
 * extraction and getting newlines wrong. `textContent` is the browser's own
 * answer to that question and is exactly what the user would get by selecting the
 * block.
 */
export function CodeBlock({
  className,
  children,
  ...props
}: React.ComponentPropsWithoutRef<"pre">) {
  const preRef = useRef<HTMLPreElement>(null);
  const [copied, setCopied] = useState(false);
  const resetTimer = useRef<ReturnType<typeof setTimeout>>(undefined);

  // Clears a pending reset on unmount. Without it, navigating away within the
  // confirmation window leaves a timer holding a setState on a gone component.
  useEffect(() => () => clearTimeout(resetTimer.current), []);

  const copy = useCallback(async () => {
    const text = preRef.current?.textContent;
    if (!text) return;

    try {
      await navigator.clipboard.writeText(text);
    } catch {
      // The Clipboard API rejects without a secure context or a user-activation
      // gesture, and in Safari when permission is refused. Swallowed: the code is
      // still selectable by hand, and an error toast for a convenience button is
      // more disruptive than the button quietly not confirming.
      return;
    }

    setCopied(true);
    clearTimeout(resetTimer.current);
    resetTimer.current = setTimeout(() => setCopied(false), 2000);
  }, []);

  return (
    <div className="group relative">
      <pre
        ref={preRef}
        /*
          tabIndex makes the block reachable by keyboard, which WCAG 2.1.1
          requires of any scrollable region: a wide code sample that can only be
          scrolled by dragging is content a keyboard user cannot read. Adding it
          also makes the element focusable, hence the focus-visible ring.
        */
        tabIndex={0}
        className={cn("focus-visible:outline-2 focus-visible:outline-ring", className)}
        {...props}
      >
        {children}
      </pre>

      <button
        type="button"
        onClick={copy}
        /*
          Visible on hover on pointer devices, and ALWAYS visible once focused —
          `focus-visible:opacity-100` is what stops this being a control a
          keyboard user can tab to but never see. On touch, where there is no
          hover, `opacity-100 sm:opacity-0` keeps it permanently visible.
        */
        className={cn(
          "absolute right-2 top-2 inline-flex size-8 items-center justify-center",
          "rounded-md border border-border bg-surface text-muted-foreground",
          "opacity-100 transition-opacity dur-fast sm:opacity-0",
          "group-hover:opacity-100 focus-visible:opacity-100",
          "hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring",
        )}
        /*
          The label changes with the state, so a screen reader announces the
          outcome. aria-live is deliberately absent: the button is focused when
          it is pressed, and a focused element whose accessible name changes is
          re-announced without a live region.
        */
        aria-label={copied ? "Code copied to clipboard" : "Copy code to clipboard"}
      >
        {copied ? (
          <Check className="size-4 text-success-text" aria-hidden />
        ) : (
          <Copy className="size-4" aria-hidden />
        )}
      </button>
    </div>
  );
}
