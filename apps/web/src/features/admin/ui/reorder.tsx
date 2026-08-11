"use client";

import * as React from "react";
import { ChevronDown, ChevronUp, GripVertical, LoaderCircle, Save } from "lucide-react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import { adminFetch, AdminApiError } from "../lib/api";
import { inputClass } from "./fields";

/**
 * Manual ordering, three ways.
 *
 * ── WHY THREE ──
 *
 * WCAG 2.5.7 (Dragging Movements) requires that anything achievable by dragging
 * also be achievable WITHOUT it. A drag-only list excludes anyone using a
 * keyboard, a switch device, a head pointer, or a trackpad they cannot hold a
 * button down on — and it is the single most common accessibility failure in
 * admin panels, because dragging is the fun part to build.
 *
 * So there are three routes to the same outcome:
 *
 *   1. DRAG, with the native HTML drag-and-drop API — fast when it suits you.
 *   2. UP/DOWN BUTTONS on every row — keyboard, switch, touch, all of it.
 *   3. A NUMERIC POSITION field — the only practical way to move item 47 to the
 *      top of a long list, by either route.
 *
 * All three write to the same local order and one Save applies it. Nothing is
 * persisted per-move: forty PATCHes while somebody tidies a list is both slow and
 * impossible to cancel.
 */

export type OrderableRow = { id: string; label: string };

export function ReorderList({
  rows,
  endpoint,
  onDone,
  onCancel,
}: {
  rows: OrderableRow[];
  /** Receives `{ ids: [...] }` as a POST. */
  endpoint: string;
  onDone: () => void;
  onCancel: () => void;
}) {
  const [order, setOrder] = React.useState(rows);
  const [dragging, setDragging] = React.useState<string | null>(null);
  const [saving, setSaving] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [announcement, setAnnouncement] = React.useState("");

  /*
   Both buttons per row, not just one.

   Moving a row to the top DISABLES its up button, and a disabled button cannot
   hold focus — the browser blurs it, focus falls to <body>, and the next Tab
   restarts from the top of the document. Driving this proved it: after one
   "move up" that landed at position 1, document.activeElement had no label.

   So focus lands on the button for the direction just moved, and falls back to
   the other one when that has become disabled — which is the same rule
   pagination uses when you reach the first page.
  */
  const itemRefs = React.useRef<Record<string, { up: HTMLButtonElement | null; down: HTMLButtonElement | null }>>({});

  function refsFor(id: string) {
    itemRefs.current[id] ??= { up: null, down: null };
    return itemRefs.current[id];
  }

  const move = React.useCallback(
    (from: number, to: number) => {
      if (to < 0 || to >= order.length || from === to) return;

      const next = [...order];
      const [item] = next.splice(from, 1);
      next.splice(to, 0, item);
      setOrder(next);

      /*
       Announced, because moving a row changes nothing a screen reader would
       otherwise report. The list's DOM order changed, and a screen reader does
       not re-read a list because it was reordered — so the move would be silent
       and the user would have no idea whether the button worked.
      */
      setAnnouncement(`${item.label} moved to position ${to + 1} of ${next.length}.`);
    },
    [order],
  );

  /*
   Focus follows the moved row.

   Without this, pressing "move up" moves the row and leaves focus on a button
   that is now attached to a DIFFERENT row — so pressing it again moves something
   else. Restoring focus to the same ITEM is what makes repeated presses walk a
   row up the list, which is the whole point of the control.
  */
  const pendingFocus = React.useRef<{ id: string; direction: "up" | "down" } | null>(null);
  React.useEffect(() => {
    const pending = pendingFocus.current;
    if (!pending) return;
    pendingFocus.current = null;

    const buttons = itemRefs.current[pending.id];
    if (!buttons) return;

    const preferred = buttons[pending.direction];
    const fallback = pending.direction === "up" ? buttons.down : buttons.up;
    const target = preferred && !preferred.disabled ? preferred : fallback;
    target?.focus();
  });

  function moveWithFocus(index: number, delta: number) {
    pendingFocus.current = { id: order[index].id, direction: delta < 0 ? "up" : "down" };
    move(index, index + delta);
  }

  async function save() {
    setSaving(true);
    setError(null);
    try {
      await adminFetch(endpoint, {
        method: "POST",
        // The WHOLE ordered list, not a pair of indices. Idempotent, and it has
        // exactly one meaning — where "move 3 to 1" means whatever the client's
        // reconstruction says, and two editors doing it at once disagree.
        body: { ids: order.map((row) => row.id) },
      });
      onDone();
    } catch (cause) {
      setError(cause instanceof AdminApiError ? cause.message : "Could not save the order.");
      setSaving(false);
    }
  }

  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        Drag a row, use the arrows, or type a position. Nothing is saved until you press
        Save.
      </p>

      {/* The live region is always present and starts empty — a region inserted
          at the same moment as its text is frequently not announced at all. */}
      <p aria-live="polite" className="sr-only">
        {announcement}
      </p>

      {error ? (
        <p role="alert" className="text-sm text-danger-fg">
          {error}
        </p>
      ) : null}

      <ol className="space-y-1.5">
        {order.map((row, index) => (
          <li
            key={row.id}
            draggable={!saving}
            onDragStart={(e) => {
              setDragging(row.id);
              // Required by Firefox: a drag with no data transfer never starts.
              e.dataTransfer.setData("text/plain", row.id);
              e.dataTransfer.effectAllowed = "move";
            }}
            onDragEnd={() => setDragging(null)}
            onDragOver={(e) => {
              // preventDefault is what marks this a valid drop target. Without
              // it the browser refuses the drop and the cursor shows "no entry".
              e.preventDefault();
              e.dataTransfer.dropEffect = "move";
            }}
            onDrop={(e) => {
              e.preventDefault();
              const id = e.dataTransfer.getData("text/plain");
              const from = order.findIndex((item) => item.id === id);
              if (from >= 0) move(from, index);
              setDragging(null);
            }}
            className={cn(
              "flex items-center gap-2 rounded-lg border border-border bg-card p-2",
              dragging === row.id && "opacity-50",
            )}
          >
            <GripVertical
              className="size-4 shrink-0 cursor-grab text-muted-foreground"
              // Decorative: it is a drag affordance, and every function it offers
              // is also on the buttons beside it, which have real labels.
              aria-hidden="true"
            />

            <span className="min-w-0 flex-1 truncate text-sm text-foreground">{row.label}</span>

            <div className="flex items-center gap-1">
              <label className="sr-only" htmlFor={`position-${row.id}`}>
                Position of {row.label}
              </label>
              <input
                id={`position-${row.id}`}
                type="number"
                min={1}
                max={order.length}
                value={index + 1}
                disabled={saving}
                onChange={(e) => {
                  const target = Number(e.target.value) - 1;
                  if (Number.isNaN(target)) return;
                  // Clamped rather than rejected: typing 99 in a list of 12 means
                  // "put it last", which is what somebody typing 99 wants.
                  move(index, Math.min(Math.max(target, 0), order.length - 1));
                }}
                className={cn(inputClass, "w-16 px-2 py-1 text-center tabular-nums")}
              />

              <Button
                ref={(node) => {
                  refsFor(row.id).up = node;
                }}
                type="button"
                variant="ghost"
                size="sm"
                disabled={saving || index === 0}
                onClick={() => moveWithFocus(index, -1)}
                aria-label={`Move ${row.label} up`}
              >
                <ChevronUp aria-hidden="true" />
              </Button>
              <Button
                ref={(node) => {
                  refsFor(row.id).down = node;
                }}
                type="button"
                variant="ghost"
                size="sm"
                disabled={saving || index === order.length - 1}
                onClick={() => moveWithFocus(index, 1)}
                aria-label={`Move ${row.label} down`}
              >
                <ChevronDown aria-hidden="true" />
              </Button>
            </div>
          </li>
        ))}
      </ol>

      <div className="flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={onCancel} disabled={saving}>
          Cancel
        </Button>
        <Button type="button" variant="primary" onClick={() => void save()} disabled={saving}>
          {saving ? (
            <LoaderCircle className="animate-spin" aria-hidden="true" />
          ) : (
            <Save aria-hidden="true" />
          )}
          Save order
        </Button>
      </div>
    </div>
  );
}
