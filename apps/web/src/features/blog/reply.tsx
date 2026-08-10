"use client";

import { useCallback, useRef, useState } from "react";
import { Reply as ReplyIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { CommentForm } from "@/features/blog/comment-form";

/**
 * A "Reply" toggle and the form it reveals.
 *
 * Its own client component so the comment list stays a Server Component: only the
 * toggle is interactive, and there is one of these per root comment rather than one
 * client boundary around the whole thread.
 */
export function Reply({ postSlug, parentId }: { postSlug: string; parentId: string }) {
  const [open, setOpen] = useState(false);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const formWrapperRef = useRef<HTMLDivElement>(null);

  const close = useCallback(() => {
    setOpen(false);
    // Focus returns to the button that opened the form. Without this, dismissing
    // the form leaves focus on a removed element and the browser drops it to
    // <body> — a keyboard user's next Tab restarts from the top of the page.
    buttonRef.current?.focus();
  }, []);

  const toggle = () => {
    const next = !open;
    setOpen(next);
    if (next) {
      // Focus the first field once the form has rendered. Opening a form and
      // leaving focus on the button means a keyboard user has to hunt for it.
      requestAnimationFrame(() => {
        formWrapperRef.current?.querySelector("input")?.focus();
      });
    }
  };

  return (
    <div className="mt-3">
      <Button
        ref={buttonRef}
        variant="ghost"
        size="sm"
        onClick={toggle}
        aria-expanded={open}
        // Points at the region this control reveals, so a screen reader can
        // navigate to it rather than having to find it by scanning.
        aria-controls={`reply-form-${parentId}`}
      >
        <ReplyIcon aria-hidden />
        {open ? "Cancel reply" : "Reply"}
      </Button>

      {open && (
        <div
          ref={formWrapperRef}
          id={`reply-form-${parentId}`}
          className="mt-4 rounded-lg border border-border bg-card p-4"
        >
          <CommentForm postSlug={postSlug} parentId={parentId} onDone={close} />
        </div>
      )}
    </div>
  );
}
