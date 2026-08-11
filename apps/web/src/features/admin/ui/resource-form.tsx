"use client";

import * as React from "react";
import { useForm, type FieldValues, type Resolver } from "react-hook-form";
import { standardSchemaResolver } from "@hookform/resolvers/standard-schema";
import { ArrowLeft, LoaderCircle, Save } from "lucide-react";

import { Button } from "@/components/ui/button";

import { AdminApiError, adminFetch } from "../lib/api";
import type { Resource } from "../resources/define";
import { FormField } from "./fields";

/**
 * The create/edit screen every resource shares.
 *
 * Fields, validation and the endpoint all come from the config. What this file
 * owns is the parts that are the same everywhere and easy to get wrong: focusing
 * the first invalid control, merging the API's field errors back into the form,
 * and not letting a double click submit twice.
 */
export function ResourceForm({
  resource,
  record,
  onDone,
  onCancel,
}: {
  resource: Resource;
  /** The record being edited, or null to create. */
  record: Record<string, unknown> | null;
  onDone: () => void;
  onCancel: () => void;
}) {
  const editing = record !== null;

  const defaults = React.useMemo(() => {
    if (!editing) return { ...resource.defaults };
    const mapped = resource.toForm ? resource.toForm(record) : record;
    // Merged over the defaults so a field the API omits — a null category —
    // still has a controlled value rather than flipping the input from
    // uncontrolled to controlled on first keystroke.
    return { ...resource.defaults, ...mapped };
  }, [editing, record, resource]);

  /*
   One cast, and this is where it belongs.

   A config author writes `z.object({ title: z.string() })`, whose input type is
   `{ title: string }` — narrower than react-hook-form's `FieldValues`. Schema
   inputs are contravariant, so the specific schema is not assignable to a
   resolver typed for the general record, even though it is exactly what should
   be passed. The resolver's own result carries `unknown` back out for the same
   reason, which is why the cast is on the resolver rather than its argument.

   Typing `Resource.schema` as `ZodType<FieldValues>` instead would push the
   problem into all fifteen configs and need an annotation on every one. One cast
   here, named and explained, is the smaller lie.
  */
  const resolver = React.useMemo(
    () =>
      standardSchemaResolver(
        resource.schema as Parameters<typeof standardSchemaResolver>[0],
      ) as Resolver<FieldValues>,
    [resource.schema],
  );

  const form = useForm<FieldValues>({
    defaultValues: defaults as FieldValues,
    // zod v4 speaks the Standard Schema interface, and @hookform/resolvers v5
    // exposes `standardSchemaResolver` for it. The older `zodResolver` is pinned
    // to zod 3's internals.
    resolver,
    // Validate on blur rather than on change: an error appearing under a field
    // while somebody is still typing their third character is noise, and it
    // moves the layout under the cursor.
    mode: "onBlur",
  });

  const [error, setError] = React.useState<string | null>(null);
  const [saving, setSaving] = React.useState(false);

  async function onSubmit(values: FieldValues) {
    if (saving) return;
    setSaving(true);
    setError(null);

    const body = resource.toRequest ? resource.toRequest(values) : values;
    const path = editing ? `${resource.endpoint}/${String(record.id)}` : resource.endpoint;

    try {
      await adminFetch(path, { method: editing ? "PUT" : "POST", body });
      onDone();
    } catch (cause) {
      if (cause instanceof AdminApiError && cause.details.length > 0) {
        /*
         The API's per-field errors are merged INTO the form.

         The client schema and the API's validation overlap but are not identical
         — the API knows about uniqueness, about the last administrator, about
         whether a slug is taken. When it refuses, its message belongs next to the
         field it names, not in a banner at the top that leaves the reader
         hunting.
        */
        let matched = false;
        for (const detail of cause.details) {
          if (resource.fields.some((field) => field.name === detail.field)) {
            form.setError(detail.field, { type: "server", message: detail.message });
            matched = true;
          }
        }
        // A field the form does not have — `body`, or a nested `images.2.alt`.
        // Shown at the top rather than silently dropped.
        if (!matched) setError(cause.details.map((d) => `${d.field}: ${d.message}`).join(" · "));
      } else {
        setError(
          cause instanceof AdminApiError ? cause.message : "The save failed. Try again.",
        );
      }
      setSaving(false);
    }
  }

  return (
    <form
      onSubmit={form.handleSubmit(onSubmit)}
      className="mx-auto max-w-3xl space-y-6"
      noValidate
    >
      <header className="flex items-center gap-3">
        <Button type="button" variant="ghost" size="sm" onClick={onCancel}>
          <ArrowLeft aria-hidden="true" />
          Back
        </Button>
        <h1 className="text-xl font-semibold tracking-tight text-foreground">
          {editing ? `Edit ${resource.singular.toLowerCase()}` : `New ${resource.singular.toLowerCase()}`}
        </h1>
      </header>

      {error ? (
        <p
          role="alert"
          className="rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger-fg"
        >
          {error}
        </p>
      ) : null}

      <div className="space-y-5 rounded-xl border border-border bg-card p-5">
        {resource.fields.map((field) => (
          <FormField
            key={field.name}
            field={field}
            control={form.control}
            error={form.formState.errors[field.name]?.message as string | undefined}
            disabled={saving}
          />
        ))}
      </div>

      <div className="flex justify-end gap-2">
        <Button type="button" variant="secondary" onClick={onCancel} disabled={saving}>
          Cancel
        </Button>
        <Button type="submit" variant="primary" disabled={saving}>
          {saving ? (
            <LoaderCircle className="animate-spin" aria-hidden="true" />
          ) : (
            <Save aria-hidden="true" />
          )}
          {editing ? "Save changes" : `Create ${resource.singular.toLowerCase()}`}
        </Button>
      </div>
    </form>
  );
}
