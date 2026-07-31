import { z } from "zod";

/**
 * Environment validation, mirroring the Go API's config.Validate().
 *
 * The point is to fail at build or boot with a named variable, rather than at
 * runtime with `fetch(undefined/api/v1/projects)` — which surfaces as an opaque
 * "Failed to parse URL" from deep inside a Server Component and tells you nothing
 * about which variable was missing.
 */

/**
 * Server-only variables. Never imported into a Client Component.
 *
 * NEXT_PUBLIC_* values are inlined into the browser bundle at build time; anything
 * here is not, and must stay that way. A server-only secret imported by a client
 * component gets silently shipped to every visitor.
 */
const serverSchema = z.object({
  /**
   * Origin the server uses to reach the API.
   *
   * Deliberately separate from NEXT_PUBLIC_API_URL. In Docker Compose the browser
   * reaches the API at http://localhost:8080 while the web container reaches it at
   * http://api:8080 over the compose network — the same URL cannot serve both, and
   * using the public one server-side fails because `localhost` inside a container
   * is the container itself.
   */
  API_INTERNAL_URL: z.string().url("must be an absolute URL"),
  NODE_ENV: z.enum(["development", "test", "production"]).default("development"),
});

/** Browser-visible variables. Inlined into the client bundle at build time. */
const clientSchema = z.object({
  NEXT_PUBLIC_API_URL: z.string().url("must be an absolute URL"),
  NEXT_PUBLIC_SITE_URL: z.string().url("must be an absolute URL"),
});

function format(error: z.ZodError): string {
  const lines = error.issues.map(
    (i) => `  - ${i.path.join(".") || "(root)"}: ${i.message}`,
  );
  return `Invalid environment configuration:\n${lines.join("\n")}`;
}

/**
 * Client env, parsed eagerly at module load.
 *
 * The properties are written out literally rather than passed as `process.env`.
 * Next.js replaces `process.env.NEXT_PUBLIC_FOO` textually at build time, so a
 * dynamic lookup like `process.env[key]` is not substituted and resolves to
 * undefined in the browser — which looks exactly like a missing variable.
 */
export const clientEnv = (() => {
  const parsed = clientSchema.safeParse({
    NEXT_PUBLIC_API_URL: process.env.NEXT_PUBLIC_API_URL,
    NEXT_PUBLIC_SITE_URL: process.env.NEXT_PUBLIC_SITE_URL,
  });
  if (!parsed.success) throw new Error(format(parsed.error));
  return parsed.data;
})();

/**
 * Server env, parsed lazily on first access.
 *
 * Lazy because this module is imported by shared code that also runs in the
 * browser. Parsing server variables eagerly would throw during client-bundle
 * evaluation, where they legitimately do not exist.
 */
let cachedServerEnv: z.infer<typeof serverSchema> | null = null;

export function serverEnv(): z.infer<typeof serverSchema> {
  if (cachedServerEnv) return cachedServerEnv;

  if (typeof window !== "undefined") {
    throw new Error(
      "serverEnv() was called in the browser — it would leak server configuration",
    );
  }

  const parsed = serverSchema.safeParse({
    API_INTERNAL_URL: process.env.API_INTERNAL_URL,
    NODE_ENV: process.env.NODE_ENV,
  });
  if (!parsed.success) throw new Error(format(parsed.error));

  cachedServerEnv = parsed.data;
  return cachedServerEnv;
}

/** Canonical site origin, without a trailing slash. */
export const siteUrl = clientEnv.NEXT_PUBLIC_SITE_URL.replace(/\/$/, "");

/** Browser-facing API base, without a trailing slash. */
export const apiUrl = clientEnv.NEXT_PUBLIC_API_URL.replace(/\/$/, "");

export const isProduction = process.env.NODE_ENV === "production";
export const isDevelopment = process.env.NODE_ENV === "development";
