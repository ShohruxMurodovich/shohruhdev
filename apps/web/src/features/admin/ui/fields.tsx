"use client";

import * as React from "react";
import { Controller, type Control, type FieldValues } from "react-hook-form";
import { Plus, X } from "lucide-react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import type { Field } from "../resources/define";
import { MarkdownField } from "./markdown-field";
import { MediaField } from "./media-field";
import { ReferenceField } from "./reference-field";

/**
 * Form field renderers.
 *
 * One component per field kind, dispatched by `renderField`. Every one of them
 * shares the same three-part structure — label, control, message — because that
 * structure is what makes a form navigable: the label is associated with `htmlFor`,
 * the help text and the error are wired through `aria-describedby`, and an invalid
 * control carries `aria-invalid`.
 *
 * Getting that wrong is invisible to a sighted user and total to a screen-reader
 * one, which is exactly why it lives in one place rather than in thirteen forms.
 */

export const inputClass = cn(
  "w-full rounded-lg border border-border-control bg-card px-3 py-2",
  "text-sm text-foreground placeholder:text-muted-foreground",
  "outline-none transition-[border-color,box-shadow] duration-150",
  "focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/40",
  "disabled:cursor-not-allowed disabled:opacity-60",
  // A red border alone would convey the error by colour only (WCAG 1.4.1). The
  // message below carries the meaning; this is reinforcement.
  "aria-[invalid=true]:border-danger",
);

type FieldProps = {
  field: Field;
  control: Control<FieldValues>;
  error?: string;
  disabled?: boolean;
};

/** Label, control, help and error, wired together. */
export function FormField({ field, control, error, disabled }: FieldProps) {
  const id = `field-${field.name}`;
  const helpId = `${id}-help`;
  const errorId = `${id}-error`;

  const describedBy =
    [field.help ? helpId : null, error ? errorId : null].filter(Boolean).join(" ") ||
    undefined;

  // A checkbox puts its label to the RIGHT of the control and is its own layout.
  if (field.kind === "boolean") {
    return (
      <div className="space-y-1.5">
        <Controller
          control={control}
          name={field.name}
          render={({ field: rhf }) => (
            <label
              htmlFor={id}
              className="flex cursor-pointer items-center gap-3 text-sm text-foreground"
            >
              <input
                id={id}
                type="checkbox"
                checked={Boolean(rhf.value)}
                onChange={(e) => rhf.onChange(e.target.checked)}
                onBlur={rhf.onBlur}
                disabled={disabled}
                aria-describedby={describedBy}
                className={cn(
                  "size-4 shrink-0 rounded border-border-control bg-card",
                  "accent-brand focus-visible:ring-2 focus-visible:ring-ring",
                )}
              />
              {field.label}
            </label>
          )}
        />
        <Messages field={field} helpId={helpId} errorId={errorId} error={error} indent />
      </div>
    );
  }

  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="block text-sm font-medium text-foreground">
        {field.label}
        {"required" in field && field.required ? (
          <>
            {" "}
            <span className="text-danger-fg" aria-hidden="true">
              *
            </span>
            <span className="sr-only">(required)</span>
          </>
        ) : null}
      </label>

      <Controller
        control={control}
        name={field.name}
        render={({ field: rhf }) => (
          <Control
            field={field as ControlField}
            id={id}
            value={rhf.value}
            onChange={rhf.onChange}
            onBlur={rhf.onBlur}
            invalid={Boolean(error)}
            describedBy={describedBy}
            disabled={disabled}
          />
        )}
      />

      <Messages field={field} helpId={helpId} errorId={errorId} error={error} />
    </div>
  );
}

function Messages({
  field,
  helpId,
  errorId,
  error,
  indent,
}: {
  field: Field;
  helpId: string;
  errorId: string;
  error?: string;
  indent?: boolean;
}) {
  return (
    <div className={cn("space-y-1", indent && "pl-7")}>
      {field.help ? (
        <p id={helpId} className="text-xs text-muted-foreground">
          {field.help}
        </p>
      ) : null}
      {error ? (
        // role="alert" so the message is announced when it appears after a failed
        // submit, rather than sitting silently under a control the user has
        // already moved away from.
        <p id={errorId} role="alert" className="text-xs text-danger-fg">
          {error}
        </p>
      ) : null}
    </div>
  );
}

/**
 * Every field kind EXCEPT boolean.
 *
 * A checkbox needs its label to the right of the control, so FormField handles it
 * before reaching here. Excluding it from this type is what makes the switch
 * below exhaustive — otherwise `assertNever` is unreachable and TypeScript
 * reports the boolean case as the error instead.
 */
type ControlField = Exclude<Field, { kind: "boolean" }>;

type ControlProps = {
  field: ControlField;
  id: string;
  value: unknown;
  onChange: (value: unknown) => void;
  onBlur: () => void;
  invalid: boolean;
  describedBy?: string;
  disabled?: boolean;
};

function Control(props: ControlProps) {
  const { field, id, value, onChange, onBlur, invalid, describedBy, disabled } = props;

  const shared = {
    id,
    onBlur,
    disabled,
    "aria-invalid": invalid || undefined,
    "aria-describedby": describedBy,
    className: inputClass,
  };

  switch (field.kind) {
    case "text":
    case "slug":
      return (
        <input
          {...shared}
          type="text"
          value={asString(value)}
          maxLength={"maxLength" in field ? field.maxLength : undefined}
          placeholder={"placeholder" in field ? field.placeholder : undefined}
          onChange={(e) => onChange(e.target.value)}
        />
      );

    case "email":
      return (
        <input
          {...shared}
          type="email"
          autoComplete="email"
          value={asString(value)}
          onChange={(e) => onChange(e.target.value)}
        />
      );

    case "password":
      return (
        <input
          {...shared}
          type="password"
          // new-password, not current-password: this control only ever SETS a
          // password. Labelling it as the current one makes a manager offer the
          // existing value, which is then saved as the new one unchanged.
          autoComplete="new-password"
          value={asString(value)}
          onChange={(e) => onChange(e.target.value)}
        />
      );

    case "url":
      return (
        <input
          {...shared}
          // `type="url"` on purpose: it brings up the right mobile keyboard. The
          // browser's own validation is NOT relied on — the API enforces the
          // http(s) scheme, because a stored `javascript:` URL is stored XSS.
          type="url"
          inputMode="url"
          placeholder={field.placeholder ?? "https://"}
          value={asString(value)}
          onChange={(e) => onChange(e.target.value)}
        />
      );

    case "textarea":
      return (
        <textarea
          {...shared}
          rows={field.rows ?? 4}
          maxLength={field.maxLength}
          value={asString(value)}
          onChange={(e) => onChange(e.target.value)}
          className={cn(inputClass, "resize-y font-sans")}
        />
      );

    case "markdown":
      return (
        <MarkdownField
          id={id}
          value={asString(value)}
          onChange={onChange}
          onBlur={onBlur}
          disabled={disabled}
          invalid={invalid}
          describedBy={describedBy}
        />
      );

    case "number":
      return (
        <input
          {...shared}
          type="number"
          inputMode="decimal"
          min={field.min}
          max={field.max}
          step={field.step ?? 1}
          value={value === undefined || value === null ? "" : String(value)}
          // An empty number input yields "", which would be sent as a string and
          // fail the API's type check. Converted here so the form's value is
          // always a number or undefined.
          onChange={(e) =>
            onChange(e.target.value === "" ? undefined : Number(e.target.value))
          }
        />
      );

    case "date":
      return (
        <input
          {...shared}
          type="date"
          value={asString(value).slice(0, 10)}
          onChange={(e) => onChange(e.target.value)}
        />
      );

    case "select":
      return (
        <select
          {...shared}
          value={asString(value)}
          onChange={(e) => onChange(e.target.value)}
        >
          {/* An explicit empty option, so a select with no value shows a prompt
              rather than silently displaying — and submitting — the first one. */}
          {!field.required ? <option value="">—</option> : null}
          {field.options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      );

    case "stringList":
      return (
        <StringListControl
          id={id}
          value={Array.isArray(value) ? (value as string[]) : []}
          onChange={onChange}
          disabled={disabled}
          placeholder={field.placeholder}
          describedBy={describedBy}
        />
      );

    case "metrics":
      return (
        <MetricsControl
          id={id}
          value={Array.isArray(value) ? (value as Metric[]) : []}
          onChange={onChange}
          disabled={disabled}
        />
      );

    case "media":
      return (
        <MediaField
          id={id}
          value={asString(value) || null}
          onChange={onChange}
          accept={field.accept ?? "image"}
          disabled={disabled}
          describedBy={describedBy}
        />
      );

    case "reference":
    case "referenceList":
      return (
        <ReferenceField
          id={id}
          endpoint={field.endpoint}
          multiple={field.kind === "referenceList"}
          labelKey={field.labelKey ?? "name"}
          valueKey={field.valueKey ?? "id"}
          value={value as string | string[] | null}
          onChange={onChange}
          onBlur={onBlur}
          disabled={disabled}
          invalid={invalid}
          describedBy={describedBy}
          required={"required" in field ? field.required : false}
        />
      );

    default:
      // Exhaustiveness: adding a Field kind without a control here is a compile
      // error rather than a blank space in a form.
      return assertNever(field);
  }
}

// ---------------------------------------------------------------------------
// list controls
// ---------------------------------------------------------------------------

/**
 * A list of free-text values.
 *
 * Each entry is its own input rather than one comma-separated field. A single
 * input means every value that legitimately contains a comma — "React, Vue" as
 * one skill — is unrepresentable, and the parsing rule is invisible to whoever is
 * typing.
 */
function StringListControl({
  id,
  value,
  onChange,
  disabled,
  placeholder,
  describedBy,
}: {
  id: string;
  value: string[];
  onChange: (next: string[]) => void;
  disabled?: boolean;
  placeholder?: string;
  describedBy?: string;
}) {
  const set = (index: number, next: string) =>
    onChange(value.map((item, i) => (i === index ? next : item)));

  const remove = (index: number) => onChange(value.filter((_, i) => i !== index));

  return (
    <div className="space-y-2" aria-describedby={describedBy}>
      {value.map((item, index) => (
        // The key is the index, and here that is correct: these rows have no
        // stable identity, reordering is not possible, and a key derived from the
        // value itself would collide on duplicates and remount on every keystroke.
        <div key={index} className="flex gap-2">
          <input
            id={index === 0 ? id : undefined}
            type="text"
            value={item}
            placeholder={placeholder}
            disabled={disabled}
            onChange={(e) => set(index, e.target.value)}
            className={inputClass}
            aria-label={`Item ${index + 1}`}
          />
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={disabled}
            onClick={() => remove(index)}
            // The visible label is an icon, so the accessible name has to say
            // WHICH row this removes — "Remove" repeated eight times is useless
            // in a screen reader's control list.
            aria-label={`Remove item ${index + 1}`}
          >
            <X aria-hidden="true" />
          </Button>
        </div>
      ))}

      <Button
        type="button"
        variant="secondary"
        size="sm"
        disabled={disabled}
        onClick={() => onChange([...value, ""])}
      >
        <Plus aria-hidden="true" />
        Add
      </Button>
    </div>
  );
}

type Metric = { label: string; value: string; icon?: string };

/** Label/value pairs — a project's outcome numbers. */
function MetricsControl({
  id,
  value,
  onChange,
  disabled,
}: {
  id: string;
  value: Metric[];
  onChange: (next: Metric[]) => void;
  disabled?: boolean;
}) {
  const set = (index: number, patch: Partial<Metric>) =>
    onChange(value.map((m, i) => (i === index ? { ...m, ...patch } : m)));

  return (
    <div className="space-y-2">
      {value.map((metric, index) => (
        <div key={index} className="flex flex-wrap gap-2 sm:flex-nowrap">
          <input
            id={index === 0 ? id : undefined}
            type="text"
            value={metric.label}
            placeholder="Concurrent sessions"
            disabled={disabled}
            onChange={(e) => set(index, { label: e.target.value })}
            className={inputClass}
            aria-label={`Metric ${index + 1} label`}
          />
          <input
            type="text"
            value={metric.value}
            placeholder="10,000+"
            disabled={disabled}
            onChange={(e) => set(index, { value: e.target.value })}
            className={cn(inputClass, "sm:max-w-40")}
            aria-label={`Metric ${index + 1} value`}
          />
          <Button
            type="button"
            variant="ghost"
            size="sm"
            disabled={disabled}
            onClick={() => onChange(value.filter((_, i) => i !== index))}
            aria-label={`Remove metric ${index + 1}`}
          >
            <X aria-hidden="true" />
          </Button>
        </div>
      ))}

      <Button
        type="button"
        variant="secondary"
        size="sm"
        disabled={disabled}
        onClick={() => onChange([...value, { label: "", value: "" }])}
      >
        <Plus aria-hidden="true" />
        Add a metric
      </Button>
    </div>
  );
}

function asString(value: unknown): string {
  if (value === null || value === undefined) return "";
  return String(value);
}

function assertNever(value: never): never {
  throw new Error(`unhandled field kind: ${JSON.stringify(value)}`);
}
