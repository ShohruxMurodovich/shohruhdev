import type { LucideIcon } from "lucide-react";
import type { ZodType } from "zod";

/**
 * `defineResource` — one config per admin screen.
 *
 * Thirteen resources share one table, one form and one set of row actions. What
 * differs between them is genuinely small: which columns to show, which fields to
 * edit, which endpoint to call, and which permission gates it. Writing thirteen
 * near-identical screens means thirteen places to fix a keyboard bug.
 *
 * ── WHY A CLIENT REGISTRY AND NOT A PROP ──
 *
 * A config cannot cross the RSC boundary. It holds zod schemas (functions), icon
 * components (functions), and cell renderers (functions) — none of which
 * serialise. Passing one from a Server Component to a Client Component is a
 * build-time error, and working around it by stripping the functions would leave
 * a config that cannot validate or render.
 *
 * So the route file passes a STRING — `<ResourceScreen resourceKey="projects" />`
 * — and `registry.ts`, which is a client module, resolves it. The string is the
 * only thing that crosses.
 */

/** A field in the create/edit form. */
export type Field =
  | { kind: "text"; name: string; label: string; help?: string; placeholder?: string; required?: boolean; maxLength?: number }
  | { kind: "slug"; name: string; label: string; help?: string; from: string }
  | { kind: "textarea"; name: string; label: string; help?: string; rows?: number; maxLength?: number; required?: boolean }
  | { kind: "markdown"; name: string; label: string; help?: string; required?: boolean }
  | { kind: "number"; name: string; label: string; help?: string; min?: number; max?: number; step?: number }
  | { kind: "boolean"; name: string; label: string; help?: string }
  | { kind: "select"; name: string; label: string; help?: string; options: { value: string; label: string }[]; required?: boolean }
  | { kind: "date"; name: string; label: string; help?: string; required?: boolean }
  | { kind: "url"; name: string; label: string; help?: string; placeholder?: string }
  | { kind: "email"; name: string; label: string; help?: string; required?: boolean }
  | { kind: "password"; name: string; label: string; help?: string; required?: boolean }
  /** A list of free-text values — tech stack, highlights, tags. */
  | { kind: "stringList"; name: string; label: string; help?: string; placeholder?: string }
  /** Label/value/icon triples — a project's outcome metrics. */
  | { kind: "metrics"; name: string; label: string; help?: string }
  /** A single asset, chosen from the media library. */
  | { kind: "media"; name: string; label: string; help?: string; accept?: "image" | "document" }
  /** A reference to another resource, loaded from an endpoint. */
  | { kind: "reference"; name: string; label: string; help?: string; endpoint: string; labelKey?: string; valueKey?: string; required?: boolean }
  /** Several references — role assignment. */
  | { kind: "referenceList"; name: string; label: string; help?: string; endpoint: string; labelKey?: string; valueKey?: string };

/** A column in the list table. */
export type Column = {
  /** Key into the row object. Dotted paths are not supported: keep DTOs flat. */
  key: string;
  label: string;
  /** How to render the value. `text` is the default. */
  render?: "text" | "badge" | "boolean" | "date" | "relative" | "number" | "tags" | "thumbnail" | "email";
  /** Hide below this breakpoint, so a table stays readable on a phone. */
  hideBelow?: "sm" | "md" | "lg";
  /** Right-align, for numbers. */
  numeric?: boolean;
};

/** A filter control above the table. */
export type Filter =
  | { kind: "search"; name: string; label: string; placeholder?: string }
  | { kind: "select"; name: string; label: string; options: { value: string; label: string }[] }
  | { kind: "toggle"; name: string; label: string };

/** A one-click action on a row. */
export type RowAction = {
  id: string;
  label: string;
  icon?: LucideIcon;
  /** Appended to the resource endpoint: `/admin/projects/{id}` + path. */
  path?: string;
  method?: "POST" | "PUT" | "PATCH" | "DELETE";
  body?: Record<string, unknown>;
  /** Confirmation copy. Present means the action asks first. */
  confirm?: { title: string; body: string; confirmLabel: string };
  /** Only offered when this returns true. */
  when?: (row: Record<string, unknown>) => boolean;
  /** Requires this permission on top of the resource's own. */
  permission?: string;
  /** Renders in the destructive style. */
  destructive?: boolean;
};

/** One admin resource. */
export type Resource = {
  /** The registry key, and the value a route file passes. */
  key: string;
  /** Singular and plural, for headings and messages. */
  singular: string;
  plural: string;
  icon: LucideIcon;
  /** A sentence under the heading, explaining what this screen is for. */
  description?: string;

  /** Base API path, e.g. `/admin/projects`. */
  endpoint: string;

  /** Permission to view. Undefined means any authenticated user. */
  readPermission?: string;
  /** Permission to create, edit and delete. */
  writePermission?: string;
  /** Role required instead of a permission, for users and settings. */
  role?: string;

  columns: Column[];
  filters?: Filter[];
  fields: Field[];

  /**
   * The form's validation schema.
   *
   * Client-side validation is a courtesy: it puts the message next to the input
   * without a round trip. The API validates everything again and is the only
   * thing that decides. Where the two disagree the API wins, and its per-field
   * errors are merged into the form.
   */
  schema: ZodType;

  /** Values a new record starts with. */
  defaults?: Record<string, unknown>;

  /** Row actions beyond edit and delete. */
  actions?: RowAction[];

  /** Manual ordering is available for this resource. */
  reorderable?: boolean;
  /** Deleted records can be listed and restored. */
  softDeleted?: boolean;
  /** The list is a flat array rather than a page envelope. */
  unpaginated?: boolean;

  /**
   * Map a form's values to the API's request body.
   *
   * Present when the two differ — the form holds a date input's `YYYY-MM-DD`
   * string where the API wants RFC 3339, or splits a value the API takes whole.
   * Absent means the values are sent as they are.
   */
  toRequest?: (values: Record<string, unknown>) => Record<string, unknown>;
  /** Map a loaded record to the form's values. The inverse of toRequest. */
  toForm?: (record: Record<string, unknown>) => Record<string, unknown>;
};

/**
 * Identity function with a type annotation.
 *
 * It exists for the inference: writing `const projects: Resource = {...}` widens
 * every literal — `render: "badge"` becomes `string` — and the union types above
 * stop catching typos. `defineResource({...})` keeps them narrow while still
 * checking the shape.
 */
export function defineResource(resource: Resource): Resource {
  return resource;
}
