import { z } from "zod";
import { serverEnv } from "@/lib/env";

/**
 * Server-side API client.
 *
 * Server-only by design — there is no browser code path here. Every read on the
 * public site happens in a Server Component, so the browser never talks to the API
 * for content: no loading spinners, no client-side waterfall, nothing to hydrate.
 * The only client-initiated write is the contact form, which goes through a Server
 * Action for the same reason.
 */

/** The API's success envelope. Every endpoint returns this shape. */
const envelopeSchema = z.object({
  data: z.unknown(),
  meta: z
    .object({
      page: z.number().optional(),
      per_page: z.number().optional(),
      total: z.number().optional(),
      total_pages: z.number().optional(),
      has_next: z.boolean().optional(),
      has_prev: z.boolean().optional(),
      degraded: z.boolean().optional(),
      reason: z.string().optional(),
    })
    .nullish(),
});

/** The API's failure envelope. */
const errorEnvelopeSchema = z.object({
  error: z.object({
    code: z.string(),
    message: z.string(),
    details: z.array(z.object({ field: z.string(), message: z.string() })).optional(),
  }),
  request_id: z.string().optional(),
});

export type ApiMeta = z.infer<typeof envelopeSchema>["meta"];
export type FieldError = { field: string; message: string };

/**
 * A failed API call.
 *
 * Carries `requestId` because the API puts the same value in its own log lines. It
 * is the difference between "the contact form broke" and one grep.
 */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly details: FieldError[] = [],
    readonly requestId?: string,
  ) {
    super(message);
    this.name = "ApiError";
  }

  /** True when the resource does not exist, so a caller can map it to notFound(). */
  get isNotFound() {
    return this.status === 404;
  }

  /** True when the request was rejected for its content rather than its shape. */
  get isValidation() {
    return this.status === 400 || this.status === 422;
  }

  get isRateLimited() {
    return this.status === 429;
  }

  /**
   * True when the action is refused rather than unauthenticated.
   *
   * Distinct from 401, and the distinction matters to the caller: a 403 on the
   * comment endpoint means comments were closed, which deserves an explanation,
   * while a 401 would mean a credential problem the visitor cannot act on.
   */
  get isForbidden() {
    return this.status === 403;
  }
}

/**
 * A successful response whose payload is missing because an optional upstream was
 * unavailable — the API answers 200 with `meta.degraded`.
 *
 * Distinct from an error on purpose. The GitHub heatmap having no data is not a
 * failure of the page it sits on, and treating it as one would render an error
 * boundary over content that is entirely healthy.
 */
export type Degraded = { degraded: true; reason: string };

export function isDegraded<T>(value: T | Degraded): value is Degraded {
  return (
    typeof value === "object" &&
    value !== null &&
    "degraded" in value &&
    (value as Degraded).degraded === true
  );
}

/** Timeout for one API call. */
const requestTimeoutMs = 10_000;

type RequestOptions = {
  /** Query parameters. Undefined and empty values are dropped. */
  query?: Record<string, string | number | boolean | string[] | undefined>;
  /** Tolerate `meta.degraded` and return a Degraded marker instead of throwing. */
  allowDegraded?: boolean;
  signal?: AbortSignal;
};

/**
 * GET a resource and validate it against `schema`.
 *
 * The schema is not optional and not decorative. The API and this app are separate
 * deployables that can drift: a renamed field would otherwise surface as
 * `undefined` rendered into the page as blank space, or as a crash three components
 * deep with a stack trace pointing at the victim rather than the cause. Validating
 * at the boundary makes the failure name the field.
 */
export async function apiGet<T>(
  path: string,
  schema: z.ZodType<T>,
  options: RequestOptions = {},
): Promise<T> {
  const result = await request(path, schema, options);
  if (isDegraded(result)) {
    // Reached only when a caller passed allowDegraded and used apiGet anyway.
    throw new ApiError(503, "service_degraded", result.reason);
  }
  return result;
}

/** GET a resource that may legitimately come back degraded. */
export async function apiGetAllowDegraded<T>(
  path: string,
  schema: z.ZodType<T>,
  options: Omit<RequestOptions, "allowDegraded"> = {},
): Promise<T | Degraded> {
  return request(path, schema, { ...options, allowDegraded: true });
}

/** A paginated response: validated items plus the metadata to render pagination. */
export type Page<T> = {
  items: T[];
  page: number;
  perPage: number;
  total: number;
  totalPages: number;
  hasNext: boolean;
  hasPrev: boolean;
};

/** GET a paginated collection. */
export async function apiGetPage<T>(
  path: string,
  itemSchema: z.ZodType<T>,
  options: RequestOptions = {},
): Promise<Page<T>> {
  const { data, meta } = await rawRequest(path, options);

  const items = z.array(itemSchema).parse(data);

  return {
    items,
    page: meta?.page ?? 1,
    perPage: meta?.per_page ?? items.length,
    total: meta?.total ?? items.length,
    totalPages: meta?.total_pages ?? 1,
    hasNext: meta?.has_next ?? false,
    hasPrev: meta?.has_prev ?? false,
  };
}

/** POST a JSON body. Used by Server Actions. */
export async function apiPost<T>(
  path: string,
  body: unknown,
  schema: z.ZodType<T>,
): Promise<T> {
  const { data } = await rawRequest(path, {}, { method: "POST", body });
  return schema.parse(data);
}

async function request<T>(
  path: string,
  schema: z.ZodType<T>,
  options: RequestOptions,
): Promise<T | Degraded> {
  const { data, meta } = await rawRequest(path, options);

  if (meta?.degraded) {
    if (!options.allowDegraded) {
      throw new ApiError(
        503,
        "service_degraded",
        meta.reason ?? "A required service is temporarily unavailable",
      );
    }
    return { degraded: true, reason: meta.reason ?? "unavailable" };
  }

  return schema.parse(data);
}

async function rawRequest(
  path: string,
  options: RequestOptions,
  init: { method?: string; body?: unknown } = {},
): Promise<{ data: unknown; meta: ApiMeta }> {
  const url = buildUrl(path, options.query);

  /**
   * A timeout is mandatory, not defensive. Without one, an API that accepts the
   * connection and then stalls holds the Server Component render open until the
   * platform's own request timeout — so a slow dependency becomes a page that never
   * responds rather than a page that degrades.
   */
  const timeout = AbortSignal.timeout(requestTimeoutMs);
  const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout;

  let response: Response;
  try {
    response = await fetch(url, {
      method: init.method ?? "GET",
      headers: {
        Accept: "application/json",
        ...(init.body ? { "Content-Type": "application/json" } : {}),
      },
      body: init.body ? JSON.stringify(init.body) : undefined,
      signal,
      /**
       * No `cache` or `next.revalidate` options. Under Cache Components those are
       * replaced by `use cache` on the calling function, which is where the
       * lifetime decision belongs — the reader knows whether it is fetching a
       * project list or a live counter; this transport does not.
       */
    });
  } catch (cause) {
    // A network failure or a timeout. Wrapped so callers have one error type to
    // handle and the message says which URL failed.
    const reason = cause instanceof Error ? cause.message : String(cause);
    throw new ApiError(
      503,
      "upstream_unreachable",
      `Could not reach the API at ${url}: ${reason}`,
    );
  }

  const text = await response.text();

  if (!response.ok) {
    throw toApiError(response, text);
  }

  let json: unknown;
  try {
    json = JSON.parse(text);
  } catch {
    throw new ApiError(
      502,
      "invalid_response",
      `The API returned a non-JSON body (${response.status}) for ${url}`,
    );
  }

  const parsed = envelopeSchema.safeParse(json);
  if (!parsed.success) {
    throw new ApiError(
      502,
      "invalid_response",
      `The API response for ${url} did not match the expected envelope`,
    );
  }
  return { data: parsed.data.data, meta: parsed.data.meta ?? null };
}

/**
 * Turn a non-2xx response into an ApiError, preserving the API's own error code and
 * per-field detail when present.
 */
function toApiError(response: Response, text: string): ApiError {
  try {
    const parsed = errorEnvelopeSchema.parse(JSON.parse(text));
    return new ApiError(
      response.status,
      parsed.error.code,
      parsed.error.message,
      parsed.error.details ?? [],
      parsed.request_id,
    );
  } catch {
    // The body was not the API's error envelope — an nginx 502 page, for instance.
    return new ApiError(
      response.status,
      "upstream_error",
      `The API responded ${response.status}`,
    );
  }
}

function buildUrl(path: string, query: RequestOptions["query"] = {}): string {
  /**
   * API_INTERNAL_URL, not NEXT_PUBLIC_API_URL. In Docker Compose the browser
   * reaches the API at localhost:8080 while this process reaches it at api:8080 over
   * the compose network — `localhost` inside a container is the container itself, so
   * using the public origin here fails with ECONNREFUSED.
   */
  const base = serverEnv().API_INTERNAL_URL.replace(/\/$/, "");
  const url = new URL(`${base}/api/v1${path}`);

  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === "") continue;
    if (Array.isArray(value)) {
      // Repeated key rather than a comma-joined value, which is what the Go
      // handler's PeekMulti reads.
      for (const item of value) {
        if (item !== "") url.searchParams.append(key, item);
      }
      continue;
    }
    url.searchParams.set(key, String(value));
  }

  return url.toString();
}
