import { clientEnv } from "@/lib/env";

/**
 * The admin's BROWSER API client.
 *
 * Deliberately separate from `lib/api/client.ts`, which is server-only and reads
 * the public site's content in Server Components. This one runs in the browser,
 * carries a Bearer token, and knows how to recover from an expired one.
 *
 * That split is not organisational tidiness. The server client reaches the API at
 * `API_INTERNAL_URL` — `http://api:8080` inside Docker Compose — which does not
 * resolve from a browser. This one uses `NEXT_PUBLIC_API_URL`. Sharing a transport
 * between them would mean one of the two is always using the wrong origin.
 */

/** A failed admin API call. */
export class AdminApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    /** Per-field messages, for rendering next to the input that caused them. */
    readonly details: { field: string; message: string }[] = [],
    readonly requestId?: string,
  ) {
    super(message);
    this.name = "AdminApiError";
  }

  /** True when the credential is missing, invalid or revoked. */
  get isUnauthorized() {
    return this.status === 401;
  }

  /** True when the caller is known but not permitted. Distinct from 401: there is
   * nothing to retry, and re-authenticating will not help. */
  get isForbidden() {
    return this.status === 403;
  }

  get isNotFound() {
    return this.status === 404;
  }

  get isConflict() {
    return this.status === 409;
  }

  get isValidation() {
    return this.status === 400 || this.status === 422;
  }

  /** The message for a given field, if the API named one. */
  fieldError(field: string): string | undefined {
    return this.details.find((d) => d.field === field)?.message;
  }
}

/**
 * The access token, held in a module variable rather than localStorage.
 *
 * ── WHY NOT localStorage ──
 *
 * An XSS that runs on this origin can read localStorage, and a token found there
 * can be exfiltrated and replayed from anywhere until it expires. A module
 * variable is not immune to XSS — script running in the page can read anything
 * the page can — but it dies with the tab, is never written anywhere persistent,
 * and cannot be recovered by a second visit.
 *
 * The refresh token, which is the long-lived credential, is an HttpOnly cookie:
 * script cannot read it at all. So the worst an injected script can take is the
 * remaining minutes of one access token.
 *
 * Module scope rather than React state so a non-React caller — the fetch wrapper
 * below — can reach it without threading a context through every call.
 */
let accessToken: string | null = null;
let accessExpiresAt = 0;

/** Listeners notified when the token changes, so React can re-render. */
const listeners = new Set<() => void>();

function notify() {
  for (const listener of listeners) listener();
}

export const tokenStore = {
  get: () => accessToken,
  expiresAt: () => accessExpiresAt,

  set(token: string, expiresInSeconds: number) {
    accessToken = token;
    accessExpiresAt = Date.now() + expiresInSeconds * 1000;
    notify();
  },

  clear() {
    accessToken = null;
    accessExpiresAt = 0;
    notify();
  },

  subscribe(listener: () => void) {
    listeners.add(listener);
    return () => listeners.delete(listener);
  },
};

function apiUrl(path: string): string {
  return `${clientEnv.NEXT_PUBLIC_API_URL.replace(/\/$/, "")}/api/v1${path}`;
}

/**
 * Refresh the access token, coalescing concurrent attempts.
 *
 * ── WHY THE SINGLE-FLIGHT MATTERS HERE ──
 *
 * The admin fires several requests on load — dashboard, counts, the user. If the
 * token has expired, every one of them gets a 401 and every one of them tries to
 * refresh. The API ROTATES refresh tokens and treats a replayed one as theft:
 * the first refresh consumes the cookie, the second presents the same value, and
 * the API revokes the entire session family. Six parallel requests would sign the
 * administrator out and look exactly like a random logout bug.
 *
 * So there is one in-flight refresh at a time, and everybody awaits it.
 */
let refreshInFlight: Promise<boolean> | null = null;

export function refreshAccessToken(): Promise<boolean> {
  refreshInFlight ??= (async () => {
    try {
      const response = await fetch(apiUrl("/auth/refresh"), {
        method: "POST",
        // Required for the refresh cookie to be sent at all: the admin and the API
        // are different origins in development, and fetch omits cookies
        // cross-origin unless told otherwise.
        credentials: "include",
        headers: { Accept: "application/json" },
      });
      if (!response.ok) {
        tokenStore.clear();
        return false;
      }
      const body = (await response.json()) as {
        data: { access_token: string; expires_in: number };
      };
      tokenStore.set(body.data.access_token, body.data.expires_in);
      return true;
    } catch {
      // A network failure is not a credential failure. The token is left alone so
      // the next request can retry rather than bouncing to the login screen
      // because the wifi dropped for a second.
      return false;
    } finally {
      refreshInFlight = null;
    }
  })();

  return refreshInFlight;
}

type RequestInit_ = {
  method?: string;
  body?: unknown;
  query?: Record<string, string | number | boolean | undefined>;
  signal?: AbortSignal;
};

/**
 * Endpoints where a 401 is a FINAL answer, not a stale token.
 *
 * Sign-in answering 401 means the password was wrong. Refreshing and retrying
 * there is wrong in three ways: it cannot help, it spends a refresh token on
 * every typo — rotating the session for nothing — and if a valid cookie happens
 * to be present it submits the same wrong password a second time, burning two
 * slots in the endpoint's per-IP rate limit instead of one.
 *
 * Found by driving the form: one wrong password produced a sign-in POST followed
 * by a refresh POST.
 */
const noRetryOn401 = ["/auth/sign-in", "/auth/refresh"];

function shouldRetry(path: string, status: number): boolean {
  return status === 401 && !noRetryOn401.some((p) => path.startsWith(p));
}

/**
 * Call the admin API.
 *
 * On 401 it refreshes ONCE and retries. Once, not in a loop: if the retry also
 * comes back 401 the session is genuinely gone, and a loop would hammer the API
 * into its own rate limit while the screen sat blank.
 */
export async function adminFetch<T>(path: string, init: RequestInit_ = {}): Promise<T> {
  const response = await send(path, init);

  if (shouldRetry(path, response.status) && (await refreshAccessToken())) {
    const retried = await send(path, init);
    return handle<T>(retried);
  }

  return handle<T>(response);
}

async function send(path: string, init: RequestInit_): Promise<Response> {
  const url = new URL(apiUrl(path));
  for (const [key, value] of Object.entries(init.query ?? {})) {
    if (value !== undefined && value !== "") url.searchParams.set(key, String(value));
  }

  const headers: Record<string, string> = { Accept: "application/json" };
  if (accessToken) headers.Authorization = `Bearer ${accessToken}`;
  if (init.body !== undefined) headers["Content-Type"] = "application/json";

  return fetch(url, {
    method: init.method ?? "GET",
    headers,
    body: init.body === undefined ? undefined : JSON.stringify(init.body),
    // Sends the refresh cookie. Only /auth/refresh and /auth/sign-out read it, but
    // omitting it per-route would mean remembering which is which.
    credentials: "include",
    signal: init.signal,
  });
}

async function handle<T>(response: Response): Promise<T> {
  const text = await response.text();

  if (!response.ok) {
    throw toError(response, text);
  }
  if (!text) {
    return undefined as T;
  }

  const body = JSON.parse(text) as { data: T };
  return body.data;
}

/** A paginated admin response. */
export type AdminPage<T> = {
  items: T[];
  page: number;
  perPage: number;
  total: number;
  totalPages: number;
};

export async function adminFetchPage<T>(
  path: string,
  init: RequestInit_ = {},
): Promise<AdminPage<T>> {
  const response = await send(path, init);

  if (shouldRetry(path, response.status) && (await refreshAccessToken())) {
    return readPage<T>(await send(path, init));
  }
  return readPage<T>(response);
}

async function readPage<T>(response: Response): Promise<AdminPage<T>> {
  const text = await response.text();
  if (!response.ok) throw toError(response, text);

  const body = JSON.parse(text) as {
    data: T[];
    meta?: { page?: number; per_page?: number; total?: number; total_pages?: number };
  };
  return {
    items: body.data ?? [],
    page: body.meta?.page ?? 1,
    perPage: body.meta?.per_page ?? body.data?.length ?? 0,
    total: body.meta?.total ?? body.data?.length ?? 0,
    totalPages: body.meta?.total_pages ?? 1,
  };
}

function toError(response: Response, text: string): AdminApiError {
  try {
    const body = JSON.parse(text) as {
      error?: { code?: string; message?: string; details?: { field: string; message: string }[] };
      request_id?: string;
    };
    return new AdminApiError(
      response.status,
      body.error?.code ?? "unknown",
      body.error?.message ?? response.statusText,
      body.error?.details ?? [],
      body.request_id,
    );
  } catch {
    // A non-JSON body means something between here and the API answered — a proxy
    // error page, most likely. Reported with the status rather than an empty
    // message, because the status is the only reliable information in it.
    return new AdminApiError(
      response.status,
      "invalid_response",
      `The API returned a non-JSON response (${response.status})`,
    );
  }
}

// ---------------------------------------------------------------------------
// session endpoints
// ---------------------------------------------------------------------------

/** The authenticated administrator, as the panel needs them. */
export type Account = {
  id: string;
  email: string;
  name: string;
  avatar_url?: string;
  roles: string[];
  permissions: string[];
  last_login_at?: string;
};

type SignInResponse = {
  access_token: string;
  expires_in: number;
  user: Account;
};

/** Sign in with an email and password. */
export async function signIn(email: string, password: string): Promise<Account> {
  const data = await adminFetch<SignInResponse>("/auth/sign-in", {
    method: "POST",
    body: { email, password },
  });
  tokenStore.set(data.access_token, data.expires_in);
  return data.user;
}

/** Sign out, denylisting the access token and clearing the refresh cookie. */
export async function signOut(): Promise<void> {
  try {
    await adminFetch("/auth/sign-out", { method: "POST" });
  } finally {
    // Cleared whatever the server said. A sign-out that fails on the network must
    // still end the session in this tab — leaving the token live because the
    // request failed is the opposite of what the button promises.
    tokenStore.clear();
  }
}

/** Load the current account. */
export function fetchAccount(): Promise<Account> {
  return adminFetch<Account>("/auth/me");
}
