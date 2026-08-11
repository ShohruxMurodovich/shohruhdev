"use client";

import * as React from "react";
import { useQuery } from "@tanstack/react-query";

import { cn } from "@/lib/utils";

import { adminFetch, adminFetchPage } from "../lib/api";
import { inputClass } from "./fields";

/**
 * A choice from another resource — a category, a role, a related project.
 *
 * Options are loaded from the endpoint the config names, so a new category
 * appears in every form that references categories without a second place to
 * update.
 */

type Option = { value: string; label: string };

export function ReferenceField({
  id,
  endpoint,
  multiple,
  labelKey,
  valueKey,
  value,
  onChange,
  onBlur,
  disabled,
  invalid,
  describedBy,
  required,
}: {
  id: string;
  endpoint: string;
  multiple: boolean;
  labelKey: string;
  valueKey: string;
  value: string | string[] | null;
  onChange: (next: string | string[] | null) => void;
  onBlur: () => void;
  disabled?: boolean;
  invalid?: boolean;
  describedBy?: string;
  required?: boolean;
}) {
  const query = useQuery({
    queryKey: ["reference", endpoint],
    queryFn: async (): Promise<Option[]> => {
      /*
       Some of these endpoints return a bare array (categories, tags, roles) and
       some a page envelope (projects). Rather than a per-endpoint flag in the
       config — one more thing to get wrong — the shape is detected: try the paged
       reader, and fall back to the plain one.
      */
      let rows: Record<string, unknown>[];
      try {
        const page = await adminFetchPage<Record<string, unknown>>(endpoint, {
          query: { per_page: 200 },
        });
        rows = page.items;
      } catch {
        rows = await adminFetch<Record<string, unknown>[]>(endpoint);
      }

      return rows.map((row) => ({
        value: String(row[valueKey] ?? ""),
        label: String(row[labelKey] ?? row[valueKey] ?? ""),
      }));
    },
  });

  /*
   An empty list rather than an error state.

   These fields are usually optional, and a form that cannot be submitted because
   a taxonomy endpoint hiccuped is worse than one with an empty dropdown.
  */
  const options = query.isPending ? null : (query.data ?? []);

  if (options === null) {
    return (
      <div className={cn(inputClass, "text-muted-foreground")} aria-busy="true">
        Loading…
      </div>
    );
  }

  if (multiple) {
    const selected = Array.isArray(value) ? value : [];
    /*
     Checkboxes, not a multi-select.

     `<select multiple>` requires ctrl-clicking to select more than one, which is
     undiscoverable, impossible on touch, and awkward with a keyboard. The lists
     here are short — three roles — so checkboxes are both simpler and better.
    */
    return (
      <fieldset
        className="space-y-2 rounded-lg border border-border-control p-3"
        aria-describedby={describedBy}
        aria-invalid={invalid || undefined}
      >
        <legend className="sr-only">Select one or more</legend>
        {options.map((option) => (
          <label
            key={option.value}
            className="flex cursor-pointer items-center gap-2.5 text-sm text-foreground"
          >
            <input
              type="checkbox"
              checked={selected.includes(option.value)}
              disabled={disabled}
              onBlur={onBlur}
              onChange={(e) =>
                onChange(
                  e.target.checked
                    ? [...selected, option.value]
                    : selected.filter((v) => v !== option.value),
                )
              }
              className="size-4 rounded border-border-control bg-card accent-brand"
            />
            {option.label}
          </label>
        ))}
      </fieldset>
    );
  }

  return (
    <select
      id={id}
      value={typeof value === "string" ? value : ""}
      onChange={(e) => onChange(e.target.value || null)}
      onBlur={onBlur}
      disabled={disabled}
      aria-invalid={invalid || undefined}
      aria-describedby={describedBy}
      className={inputClass}
    >
      {!required ? <option value="">—</option> : null}
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.label}
        </option>
      ))}
    </select>
  );
}
