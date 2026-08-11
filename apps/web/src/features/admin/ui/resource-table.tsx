"use client";

import * as React from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowUpDown, LoaderCircle, Pencil, Plus, Trash2 } from "lucide-react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import { AdminApiError, adminFetch, adminFetchPage } from "../lib/api";
import type { Column, Resource, RowAction } from "../resources/define";
import { useAccount } from "../session-provider";
import { ConfirmDialog } from "./confirm-dialog";
import { ReorderList, type OrderableRow } from "./reorder";
import { formatBytes } from "./upload";

/** A record in the list. Shape varies by resource, so this is the honest type. */
export type Row = Record<string, unknown>;

/**
 * The list screen every resource shares.
 *
 * Filters, a table, pagination and row actions, all driven by the resource
 * config. Thirteen hand-written tables would be thirteen places for the same
 * keyboard bug.
 */
export function ResourceTable({
  resource,
  onEdit,
  onCreate,
}: {
  resource: Resource;
  onEdit: (row: Row) => void;
  onCreate: () => void;
}) {
  const { can, hasRole } = useAccount();

  const [page, setPage] = React.useState(1);
  const [filters, setFilters] = React.useState<Record<string, string>>({});
  const [actionError, setActionError] = React.useState<string | null>(null);
  const [pending, setPending] = React.useState<RowAction | null>(null);
  const [pendingRow, setPendingRow] = React.useState<Row | null>(null);
  const [busyId, setBusyId] = React.useState<string | null>(null);
  const [reordering, setReordering] = React.useState(false);

  const mayWrite = resource.role
    ? hasRole(resource.role)
    : !resource.writePermission || can(resource.writePermission);

  const queryClient = useQueryClient();

  /*
   The key IS the dependency list.

   Changing a filter or a page changes the key, and react-query refetches — no
   effect, no cancellation flag, and no chance of a slow response for page 1
   landing after a fast one for page 2 and overwriting it.
  */
  const queryKey = [resource.endpoint, filters, page] as const;

  const query = useQuery({
    queryKey,
    queryFn: async () => {
      if (resource.unpaginated) {
        const items = await adminFetch<Row[]>(resource.endpoint, { query: filters });
        return { items, total: items.length, totalPages: 1 };
      }
      const result = await adminFetchPage<Row>(resource.endpoint, {
        query: { ...filters, page, per_page: 25 },
      });
      return { items: result.items, total: result.total, totalPages: result.totalPages };
    },
  });

  const rows = query.data?.items ?? null;
  const total = query.data?.total ?? 0;
  const totalPages = query.data?.totalPages ?? 1;

  const reload = React.useCallback(
    () => queryClient.invalidateQueries({ queryKey: [resource.endpoint] }),
    [queryClient, resource.endpoint],
  );

  const error =
    actionError ??
    (query.error
      ? query.error instanceof AdminApiError && query.error.isForbidden
        ? "Your role does not include access to this."
        : "Could not load this list."
      : null);

  async function run(action: RowAction, row: Row) {
    const id = String(row.id);
    setBusyId(id);
    setActionError(null);
    try {
      await adminFetch(`${resource.endpoint}/${id}${action.path ?? ""}`, {
        method: action.method ?? "POST",
        body: action.body,
      });
      await reload();
    } catch (cause) {
      setActionError(
        cause instanceof AdminApiError
          ? (cause.details[0]?.message ?? cause.message)
          : "That action failed.",
      );
    } finally {
      setBusyId(null);
      setPending(null);
      setPendingRow(null);
    }
  }

  const actions = React.useMemo(() => {
    const base: RowAction[] = [...(resource.actions ?? [])];
    if (mayWrite) {
      base.push({
        id: "delete",
        label: "Delete",
        icon: Trash2,
        method: "DELETE",
        destructive: true,
        confirm: {
          title: `Delete this ${resource.singular.toLowerCase()}?`,
          body: resource.softDeleted
            ? "It moves to the bin and can be restored."
            : "This cannot be undone.",
          confirmLabel: "Delete",
        },
      });
    }
    return base.filter((action) => !action.permission || can(action.permission));
  }, [resource, mayWrite, can]);

  if (reordering && rows) {
    return (
      <div className="space-y-4">
        <h1 className="text-xl font-semibold tracking-tight text-foreground">
          Reorder {resource.plural.toLowerCase()}
        </h1>
        <ReorderList
          rows={rows.map(toOrderable)}
          endpoint={`${resource.endpoint}/reorder`}
          onDone={() => {
            setReordering(false);
            void reload();
          }}
          onCancel={() => setReordering(false)}
        />
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-foreground">
            {resource.plural}
          </h1>
          {resource.description ? (
            <p className="mt-1 text-sm text-muted-foreground">{resource.description}</p>
          ) : null}
        </div>
        <div className="flex gap-2">
          {mayWrite && resource.reorderable && (rows?.length ?? 0) > 1 ? (
            <Button
              type="button"
              variant="secondary"
              size="sm"
              onClick={() => setReordering(true)}
            >
              <ArrowUpDown aria-hidden="true" />
              Reorder
            </Button>
          ) : null}
          {mayWrite ? (
            <Button type="button" variant="primary" size="sm" onClick={onCreate}>
              <Plus aria-hidden="true" />
              New {resource.singular.toLowerCase()}
            </Button>
          ) : null}
        </div>
      </header>

      {resource.filters?.length ? (
        <Filters
          resource={resource}
          values={filters}
          onChange={(next) => {
            setFilters(next);
            // Back to page one: staying on page 4 of a filter that now matches
            // two rows shows an empty table that looks like a broken query.
            setPage(1);
          }}
        />
      ) : null}

      {error ? (
        <p role="alert" className="rounded-lg border border-border bg-card px-4 py-3 text-sm text-danger-fg">
          {error}
        </p>
      ) : null}

      {rows === null ? (
        <p className="flex items-center gap-2 py-8 text-sm text-muted-foreground">
          <LoaderCircle className="size-4 animate-spin" aria-hidden="true" />
          <span aria-live="polite">Loading…</span>
        </p>
      ) : rows.length === 0 ? (
        <p className="rounded-lg border border-dashed border-border-control px-4 py-10 text-center text-sm text-muted-foreground">
          {Object.values(filters).some(Boolean)
            ? "Nothing matches these filters."
            : `No ${resource.plural.toLowerCase()} yet.`}
        </p>
      ) : (
        /*
          The scroll container carries tabindex=0 and a label.

          A region that scrolls must be reachable by keyboard (WCAG 2.1.1) — a
          table wider than a phone is otherwise content a keyboard user cannot
          reach the right-hand side of at all.
        */
        <div
          tabIndex={0}
          role="region"
          aria-label={`${resource.plural} table`}
          className="overflow-x-auto rounded-xl border border-border focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <table className="w-full min-w-max border-collapse text-sm">
            <thead>
              <tr className="border-b border-border bg-card">
                {resource.columns.map((column) => (
                  <th
                    key={column.key}
                    scope="col"
                    className={cn(
                      "px-3 py-2.5 text-left text-xs font-medium uppercase tracking-wide text-muted-foreground",
                      column.numeric && "text-right",
                      hideClass(column.hideBelow),
                    )}
                  >
                    {column.label}
                  </th>
                ))}
                {actions.length > 0 || mayWrite ? (
                  <th scope="col" className="px-3 py-2.5 text-right">
                    <span className="sr-only">Actions</span>
                  </th>
                ) : null}
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr
                  key={String(row.id)}
                  className={cn(
                    "border-b border-border last:border-0 transition-colors hover:bg-card",
                    // A deleted row is dimmed AND labelled, because dimming alone
                    // conveys the state by colour (WCAG 1.4.1).
                    row.deleted_at ? "opacity-60" : "",
                  )}
                >
                  {resource.columns.map((column) => (
                    <td
                      key={column.key}
                      className={cn(
                        "px-3 py-2.5 text-foreground",
                        column.numeric && "text-right tabular-nums",
                        hideClass(column.hideBelow),
                      )}
                    >
                      <Cell column={column} row={row} />
                    </td>
                  ))}

                  {actions.length > 0 || mayWrite ? (
                    <td className="px-3 py-2.5">
                      <div className="flex items-center justify-end gap-1">
                        {mayWrite ? (
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            onClick={() => onEdit(row)}
                            aria-label={`Edit ${rowLabel(resource, row)}`}
                          >
                            <Pencil aria-hidden="true" />
                          </Button>
                        ) : null}

                        {actions
                          .filter((action) => !action.when || action.when(row))
                          .map((action) => {
                            const Icon = action.icon;
                            return (
                              <Button
                                key={action.id}
                                type="button"
                                variant={action.destructive ? "ghost" : "ghost"}
                                size="sm"
                                disabled={busyId === String(row.id)}
                                onClick={() => {
                                  if (action.confirm) {
                                    setPending(action);
                                    setPendingRow(row);
                                  } else {
                                    void run(action, row);
                                  }
                                }}
                                // The accessible name names the ROW. "Delete"
                                // twelve times over is unusable in a screen
                                // reader's list of controls.
                                aria-label={`${action.label} ${rowLabel(resource, row)}`}
                                className={action.destructive ? "text-danger-fg" : undefined}
                              >
                                {Icon ? <Icon aria-hidden="true" /> : action.label}
                              </Button>
                            );
                          })}
                      </div>
                    </td>
                  ) : null}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {!resource.unpaginated && totalPages > 1 ? (
        <nav
          aria-label="Pagination"
          className="flex items-center justify-between gap-3 text-sm"
        >
          <p className="text-muted-foreground">
            Page {page} of {totalPages} · {total.toLocaleString("en-GB")} total
          </p>
          <div className="flex gap-2">
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={page <= 1}
              onClick={() => setPage((p) => p - 1)}
            >
              Previous
            </Button>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              disabled={page >= totalPages}
              onClick={() => setPage((p) => p + 1)}
            >
              Next
            </Button>
          </div>
        </nav>
      ) : null}

      {pending && pendingRow ? (
        <ConfirmDialog
          title={pending.confirm!.title}
          body={pending.confirm!.body}
          confirmLabel={pending.confirm!.confirmLabel}
          destructive={pending.destructive}
          onConfirm={() => void run(pending, pendingRow)}
          onCancel={() => {
            setPending(null);
            setPendingRow(null);
          }}
        />
      ) : null}
    </div>
  );
}

function Filters({
  resource,
  values,
  onChange,
}: {
  resource: Resource;
  values: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
}) {
  return (
    <div className="flex flex-wrap items-end gap-3">
      {resource.filters!.map((filter) => {
        const id = `filter-${filter.name}`;
        if (filter.kind === "search") {
          return (
            <div key={filter.name} className="min-w-48 flex-1">
              <label htmlFor={id} className="mb-1 block text-xs font-medium text-muted-foreground">
                {filter.label}
              </label>
              <input
                id={id}
                type="search"
                value={values[filter.name] ?? ""}
                placeholder={filter.placeholder}
                onChange={(e) => onChange({ ...values, [filter.name]: e.target.value })}
                className="w-full rounded-lg border border-border-control bg-card px-3 py-1.5 text-sm text-foreground outline-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/40"
              />
            </div>
          );
        }
        if (filter.kind === "toggle") {
          return (
            <label key={filter.name} htmlFor={id} className="flex items-center gap-2 pb-1.5 text-sm text-foreground">
              <input
                id={id}
                type="checkbox"
                checked={values[filter.name] === "true"}
                onChange={(e) =>
                  onChange({ ...values, [filter.name]: e.target.checked ? "true" : "" })
                }
                className="size-4 rounded border-border-control bg-card accent-brand"
              />
              {filter.label}
            </label>
          );
        }
        return (
          <div key={filter.name}>
            <label htmlFor={id} className="mb-1 block text-xs font-medium text-muted-foreground">
              {filter.label}
            </label>
            <select
              id={id}
              value={values[filter.name] ?? ""}
              onChange={(e) => onChange({ ...values, [filter.name]: e.target.value })}
              className="rounded-lg border border-border-control bg-card px-3 py-1.5 text-sm text-foreground outline-none focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/40"
            >
              <option value="">All</option>
              {filter.options.map((option) => (
                <option key={option.value} value={option.value}>
                  {option.label}
                </option>
              ))}
            </select>
          </div>
        );
      })}
    </div>
  );
}

function Cell({ column, row }: { column: Column; row: Row }) {
  const value = row[column.key];

  switch (column.render) {
    case "badge":
      return value ? <Badge value={String(value)} /> : null;

    case "boolean":
      return (
        <span className={value ? "text-brand-fg" : "text-muted-foreground"}>
          {/* The word, not a tick — a tick alone is a colour-and-shape signal
              with no text alternative. */}
          {value ? "Yes" : "No"}
        </span>
      );

    case "date":
      return <span className="tabular-nums">{formatDate(value)}</span>;

    case "relative":
      return <span>{formatRelative(value)}</span>;

    case "number":
      return (
        <span className="tabular-nums">
          {typeof value === "number" ? value.toLocaleString("en-GB") : "—"}
        </span>
      );

    case "tags":
      return Array.isArray(value) && value.length > 0 ? (
        <span className="flex flex-wrap gap-1">
          {(value as string[]).slice(0, 4).map((tag) => (
            <span key={tag} className="rounded bg-accent px-1.5 py-0.5 text-xs text-muted-foreground">
              {tag}
            </span>
          ))}
          {value.length > 4 ? (
            <span className="text-xs text-muted-foreground">+{value.length - 4}</span>
          ) : null}
        </span>
      ) : (
        <span className="text-muted-foreground">—</span>
      );

    case "thumbnail":
      return typeof value === "string" && value ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={value}
          alt=""
          width={40}
          height={40}
          loading="lazy"
          decoding="async"
          className="size-10 rounded object-cover"
        />
      ) : (
        <span className="text-muted-foreground">—</span>
      );

    case "email":
      return typeof value === "string" && value ? (
        <a href={`mailto:${value}`} className="text-brand-fg hover:underline">
          {value}
        </a>
      ) : (
        <span className="text-muted-foreground">—</span>
      );

    default:
      if (value === null || value === undefined || value === "") {
        return <span className="text-muted-foreground">—</span>;
      }
      if (typeof value === "number" && column.key === "size_bytes") {
        return <span className="tabular-nums">{formatBytes(value)}</span>;
      }
      return <span className="line-clamp-1">{String(value)}</span>;
  }
}

/**
 * A status pill.
 *
 * The colour is a hint, never the message: the status word is always present, so
 * the meaning survives greyscale, colour-blindness and a screen reader.
 */
function Badge({ value }: { value: string }) {
  const tone =
    value === "published" || value === "approved" || value === "replied"
      ? "bg-brand/15 text-brand-fg"
      : value === "draft" || value === "pending" || value === "new"
        ? "bg-accent text-foreground"
        : value === "spam" || value === "rejected"
          ? "bg-danger/15 text-danger-fg"
          : "bg-accent text-muted-foreground";

  return (
    <span className={cn("inline-block rounded px-2 py-0.5 text-xs font-medium capitalize", tone)}>
      {value}
    </span>
  );
}

function hideClass(breakpoint: Column["hideBelow"]): string | undefined {
  if (!breakpoint) return undefined;
  return { sm: "hidden sm:table-cell", md: "hidden md:table-cell", lg: "hidden lg:table-cell" }[
    breakpoint
  ];
}

/** A row reduced to what the reorder list renders. */
function toOrderable(row: Row): OrderableRow {
  return { id: String(row.id), label: humanLabel(row) };
}

/** The most human thing on the row, for an action's accessible name. */
function rowLabel(resource: Resource, row: Row): string {
  return humanLabel(row) || resource.singular.toLowerCase();
}

function humanLabel(row: Row): string {
  for (const key of ["title", "name", "author_name", "subject", "original_name", "email", "label", "slug"]) {
    const value = row[key];
    if (typeof value === "string" && value) return value;
  }
  return "";
}

function formatDate(value: unknown): string {
  if (typeof value !== "string" || !value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleDateString("en-GB", { day: "2-digit", month: "short", year: "numeric" });
}

function formatRelative(value: unknown): string {
  if (typeof value !== "string" || !value) return "—";
  const then = new Date(value).getTime();
  if (Number.isNaN(then)) return "—";

  const seconds = Math.round((then - Date.now()) / 1000);
  const format = new Intl.RelativeTimeFormat("en-GB", { numeric: "auto" });
  const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ["year", 31_536_000],
    ["month", 2_592_000],
    ["day", 86_400],
    ["hour", 3_600],
    ["minute", 60],
  ];
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) return format.format(Math.round(seconds / size), unit);
  }
  return format.format(seconds, "second");
}
