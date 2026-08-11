"use client";

import * as React from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { LoaderCircle, Save } from "lucide-react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import { AdminApiError, adminFetch } from "./lib/api";
import { useAccount } from "./session-provider";
import { inputClass } from "./ui/fields";

type Setting = {
  key: string;
  value: string;
  kind: string;
  group: string;
  label: string;
  description: string;
  sort_order: number;
  is_public: boolean;
};

/**
 * Settings: one form, submitted as a batch.
 *
 * Not a resource table, because settings are not records an administrator
 * creates and deletes — they are a fixed set declared by the seed, with a kind
 * that decides how each is validated. The API refuses an unknown key for exactly
 * that reason: a key invented over the API would arrive with no type, no group,
 * and an is_public flag defaulting to whatever the insert happened to set.
 *
 * The whole form saves at once because the API writes nothing when any value
 * fails. A per-field save would leave the site half-configured when the third
 * field is wrong.
 */
export function SettingsScreen() {
  const { hasRole } = useAccount();

  const queryClient = useQueryClient();

  const query = useQuery({
    queryKey: ["/admin/settings"],
    queryFn: () => adminFetch<Setting[]>("/admin/settings"),
  });

  const settings = query.data ?? null;

  /*
   Edits live in their own state, keyed off the loaded values.

   `values` is seeded from the query rather than mirroring it, because this form
   is the one place in the admin where local state must SURVIVE a refetch — an
   editor halfway through changing four fields would otherwise lose them when the
   window regains focus.
  */
  const [edits, setEdits] = React.useState<Record<string, string>>({});
  const [fieldErrors, setFieldErrors] = React.useState<Record<string, string>>({});
  const [saveError, setSaveError] = React.useState<string | null>(null);
  const [saved, setSaved] = React.useState(false);
  const [saving, setSaving] = React.useState(false);

  const values = React.useMemo(() => {
    const base = Object.fromEntries((settings ?? []).map((row) => [row.key, row.value]));
    return { ...base, ...edits };
  }, [settings, edits]);

  const setValues = React.useCallback(
    (next: Record<string, string> | ((current: Record<string, string>) => Record<string, string>)) => {
      setEdits((current) => (typeof next === "function" ? next(current) : next));
    },
    [],
  );

  const error =
    saveError ??
    (query.error
      ? query.error instanceof AdminApiError && query.error.isForbidden
        ? "Settings are administrator-only."
        : "Could not load the settings."
      : null);

  const groups = React.useMemo(() => {
    if (!settings) return [];
    const byGroup = new Map<string, Setting[]>();
    for (const setting of settings) {
      const list = byGroup.get(setting.group) ?? [];
      list.push(setting);
      byGroup.set(setting.group, list);
    }
    for (const list of byGroup.values()) {
      list.sort((a, b) => a.sort_order - b.sort_order || a.key.localeCompare(b.key));
    }
    return [...byGroup.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [settings]);

  /*
   The role check sits AFTER every hook.

   An early return above them would call a different number of hooks depending on
   the role, which React refuses — hooks are matched by call order, so a
   conditional one shifts every hook after it onto the wrong slot. Caught by
   rules-of-hooks; the fix is to compute everything and then decide what to
   render.
  */
  const allowed = hasRole("admin");

  const dirty =
    settings !== null && settings.some((setting) => values[setting.key] !== setting.value);

  async function save() {
    if (saving || !settings) return;
    setSaving(true);
    setSaveError(null);
    setFieldErrors({});
    setSaved(false);

    // Only what CHANGED. Sending every key would re-validate forty values to
    // save two, and would make an unrelated pre-existing invalid value block a
    // save it has nothing to do with.
    const changed = settings
      .filter((setting) => values[setting.key] !== setting.value)
      .map((setting) => ({ key: setting.key, value: values[setting.key] ?? "" }));

    try {
      await adminFetch<Setting[]>("/admin/settings", {
        method: "PUT",
        body: { settings: changed },
      });
      // The edits are cleared and the query refetched, so what is on screen is
      // what the API stored rather than what was typed at it.
      setEdits({});
      await queryClient.invalidateQueries({ queryKey: ["/admin/settings"] });
      setSaved(true);
    } catch (cause) {
      if (cause instanceof AdminApiError && cause.details.length > 0) {
        // The API names the field as `settings.<key>`; stripped so the message
        // lands under the input rather than in a banner.
        setFieldErrors(
          Object.fromEntries(
            cause.details.map((d) => [d.field.replace(/^settings\./, ""), d.message]),
          ),
        );
        setSaveError("Nothing was saved. Fix the values below and try again.");
      } else {
        setSaveError(cause instanceof AdminApiError ? cause.message : "The save failed.");
      }
    } finally {
      setSaving(false);
    }
  }


  if (!allowed) {
    return (
      <div className="mx-auto max-w-lg py-16 text-center">
        <h1 className="text-lg font-semibold text-foreground">Not available to your role</h1>
        <p className="mt-2 text-sm text-muted-foreground">
          Settings are restricted to administrators.
        </p>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <header>
        <h1 className="text-xl font-semibold tracking-tight text-foreground">Settings</h1>
        <p className="mt-1 text-sm text-muted-foreground">
          Content that changes without a deploy. Anything that changes behaviour lives in
          environment config instead.
        </p>
      </header>

      {error ? (
        <p
          role="alert"
          className="rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger-fg"
        >
          {error}
        </p>
      ) : null}

      {/* A polite live region: a save confirmation should be announced, but not
          interrupt what a screen reader is already reading. */}
      <p aria-live="polite" className="sr-only">
        {saved ? "Settings saved." : ""}
      </p>

      {settings === null ? (
        <p className="flex items-center gap-2 text-sm text-muted-foreground">
          <LoaderCircle className="size-4 animate-spin" aria-hidden="true" />
          Loading…
        </p>
      ) : (
        groups.map(([group, rows]) => (
          <section key={group} className="space-y-4 rounded-xl border border-border bg-card p-5">
            <h2 className="text-sm font-medium capitalize text-foreground">{group}</h2>

            {rows.map((setting) => (
              <SettingControl
                key={setting.key}
                setting={setting}
                value={values[setting.key] ?? ""}
                error={fieldErrors[setting.key]}
                disabled={saving}
                onChange={(next) => {
                  setValues((current) => ({ ...current, [setting.key]: next }));
                  setSaved(false);
                }}
              />
            ))}
          </section>
        ))
      )}

      <div className="flex items-center justify-end gap-3">
        {saved ? <p className="text-sm text-brand-fg">Saved.</p> : null}
        <Button
          type="button"
          variant="primary"
          // Disabled while nothing has changed: a save button that always looks
          // available invites a click that does nothing and says nothing.
          disabled={!dirty || saving}
          onClick={() => void save()}
        >
          {saving ? (
            <LoaderCircle className="animate-spin" aria-hidden="true" />
          ) : (
            <Save aria-hidden="true" />
          )}
          Save changes
        </Button>
      </div>
    </div>
  );
}

/** One setting, rendered according to its declared kind. */
function SettingControl({
  setting,
  value,
  error,
  disabled,
  onChange,
}: {
  setting: Setting;
  value: string;
  error?: string;
  disabled?: boolean;
  onChange: (next: string) => void;
}) {
  const id = `setting-${setting.key}`;
  const describedBy = [setting.description ? `${id}-help` : null, error ? `${id}-error` : null]
    .filter(Boolean)
    .join(" ") || undefined;

  const control = () => {
    switch (setting.kind) {
      case "boolean":
        return (
          <label htmlFor={id} className="flex cursor-pointer items-center gap-3 text-sm text-foreground">
            <input
              id={id}
              type="checkbox"
              checked={value === "true"}
              disabled={disabled}
              aria-describedby={describedBy}
              onChange={(e) => onChange(e.target.checked ? "true" : "false")}
              className="size-4 rounded border-border-control bg-card accent-brand"
            />
            {setting.label}
          </label>
        );

      case "text":
      case "json":
        return (
          <textarea
            id={id}
            rows={setting.kind === "json" ? 6 : 3}
            value={value}
            disabled={disabled}
            aria-invalid={Boolean(error) || undefined}
            aria-describedby={describedBy}
            onChange={(e) => onChange(e.target.value)}
            className={cn(inputClass, "resize-y", setting.kind === "json" && "font-mono text-xs")}
          />
        );

      case "number":
        return (
          <input
            id={id}
            type="number"
            inputMode="decimal"
            value={value}
            disabled={disabled}
            aria-invalid={Boolean(error) || undefined}
            aria-describedby={describedBy}
            onChange={(e) => onChange(e.target.value)}
            className={inputClass}
          />
        );

      case "color":
        return (
          <div className="flex items-center gap-2">
            <input
              id={id}
              type="text"
              value={value}
              disabled={disabled}
              aria-invalid={Boolean(error) || undefined}
              aria-describedby={describedBy}
              onChange={(e) => onChange(e.target.value)}
              className={cn(inputClass, "max-w-40 font-mono")}
            />
            {/* A swatch, marked decorative: the hex value beside it is the
                accessible information. */}
            <span
              aria-hidden="true"
              className="size-8 shrink-0 rounded border border-border-control"
              style={{ backgroundColor: /^#[0-9a-fA-F]{3,6}$/.test(value) ? value : undefined }}
            />
          </div>
        );

      default:
        return (
          <input
            id={id}
            type={setting.kind === "url" ? "url" : "text"}
            value={value}
            disabled={disabled}
            aria-invalid={Boolean(error) || undefined}
            aria-describedby={describedBy}
            onChange={(e) => onChange(e.target.value)}
            className={inputClass}
          />
        );
    }
  };

  return (
    <div className="space-y-1.5">
      {setting.kind !== "boolean" ? (
        <label htmlFor={id} className="flex items-center gap-2 text-sm font-medium text-foreground">
          {setting.label}
          {setting.is_public ? (
            <span className="rounded bg-accent px-1.5 py-0.5 text-[10px] font-normal uppercase tracking-wide text-muted-foreground">
              public
            </span>
          ) : null}
        </label>
      ) : null}

      {control()}

      {setting.description ? (
        <p id={`${id}-help`} className="text-xs text-muted-foreground">
          {setting.description}
        </p>
      ) : null}
      {error ? (
        <p id={`${id}-error`} role="alert" className="text-xs text-danger-fg">
          {error}
        </p>
      ) : null}
    </div>
  );
}
