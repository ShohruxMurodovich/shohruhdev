"use client";

import * as React from "react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

/**
 * A confirmation before something irreversible.
 *
 * A real `<dialog>` opened with showModal(), so the browser supplies the focus
 * trap, the Escape handler, the inert backdrop and the return of focus to the
 * control that opened it. Every one of those is routinely reimplemented in
 * userland, and routinely reimplemented incompletely — most often the focus trap,
 * which is where a keyboard user tabs out of the dialog and into the page behind
 * it while a modal is still on screen.
 */
export function ConfirmDialog({
  title,
  body,
  confirmLabel,
  destructive,
  onConfirm,
  onCancel,
}: {
  title: string;
  body: string;
  confirmLabel: string;
  destructive?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  const ref = React.useRef<HTMLDialogElement>(null);
  const cancelRef = React.useRef<HTMLButtonElement>(null);

  React.useEffect(() => {
    ref.current?.showModal();
    /*
     Focus starts on CANCEL, not on the confirm button.

     A destructive dialog whose confirm button has focus turns a reflexive Enter —
     the keystroke that opened it, still under the finger — into the deletion.
     Starting on cancel means the safe answer is the accidental one.
    */
    cancelRef.current?.focus();
  }, []);

  return (
    <dialog
      ref={ref}
      onClose={onCancel}
      aria-labelledby="confirm-title"
      aria-describedby="confirm-body"
      className={cn(
        "m-auto w-[min(26rem,92vw)] rounded-xl border border-border bg-card p-5",
        "text-foreground backdrop:bg-background/70 backdrop:backdrop-blur-sm",
      )}
    >
      <h2 id="confirm-title" className="text-base font-semibold">
        {title}
      </h2>
      <p id="confirm-body" className="mt-2 text-sm text-muted-foreground">
        {body}
      </p>

      <div className="mt-5 flex justify-end gap-2">
        <Button
          ref={cancelRef}
          type="button"
          variant="secondary"
          size="sm"
          onClick={() => ref.current?.close()}
        >
          Cancel
        </Button>
        <Button
          type="button"
          variant={destructive ? "destructive" : "primary"}
          size="sm"
          onClick={() => {
            // Closed first, so focus returns to the invoking control before the
            // list re-renders underneath and the element it would return to is
            // gone — which drops focus to <body> and loses a keyboard user's place.
            ref.current?.close();
            onConfirm();
          }}
        >
          {confirmLabel}
        </Button>
      </div>
    </dialog>
  );
}
