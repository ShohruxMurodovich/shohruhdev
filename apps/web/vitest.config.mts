import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
      /**
       * `server-only` throws on import outside a React Server Component, which is
       * exactly its job — it is how a stray client import of the content pipeline
       * becomes a build error rather than a 3 MB browser bundle.
       *
       * Vitest is neither a server nor a client, so it resolves the throwing
       * entry point and the content tests cannot import the module under test.
       * Aliasing it to an empty module is the standard escape hatch and does not
       * weaken the guarantee: the real check happens in `next build`, which
       * resolves the `react-server` condition properly.
       */
      "server-only": fileURLToPath(new URL("./tests/stubs/empty.ts", import.meta.url)),
    },
  },
  test: {
    /**
     * Node by default. The contrast suite is pure Node — it reads a file and does
     * arithmetic — so running it under jsdom would add setup cost for nothing.
     *
     * Component tests opt into jsdom with a docblock at the top of the file:
     *
     *   // @vitest-environment jsdom
     *
     * Vitest 4 removed `environmentMatchGlobs`; the per-file directive is its
     * replacement, and it has the advantage of being visible in the test file
     * rather than inferred from a glob in a config somewhere else.
     */
    environment: "node",
    /**
     * The public env vars lib/env.ts validates at import time.
     *
     * Supplied here rather than loosening the schema. That validation is
     * deliberately strict — a missing NEXT_PUBLIC_API_URL should fail the build
     * rather than produce a site that fetches from `undefined/api/v1` — and a
     * test run is a legitimate context that has no .env loaded. Fixed values keep
     * the external-link assertions deterministic regardless of the developer's
     * local configuration.
     */
    env: {
      NEXT_PUBLIC_SITE_URL: "https://shohruhdev.uz",
      NEXT_PUBLIC_API_URL: "http://localhost:8080/api/v1",
    },
    /**
     * `.tsx` as well as `.ts` under tests/.
     *
     * This previously matched only `tests/**` + `.test.ts`, which silently SKIPPED
     * component tests — vitest reported a green run by never collecting them at all,
     * which is the worst possible failure mode for a test runner. The Markdown
     * security suite is a .tsx file and was invisible until this was widened.
     */
    include: ["tests/**/*.test.{ts,tsx}", "src/**/*.test.{ts,tsx}"],
    globals: false,
    // Fail loudly on an unhandled rejection instead of passing with a warning
    // buried in the output.
    dangerouslyIgnoreUnhandledErrors: false,
    coverage: {
      provider: "v8",
      include: ["src/lib/**", "src/features/**/logic.ts"],
      // Coverage is measured on pure logic only. Chasing a percentage through
      // JSX produces tests that assert markup rather than behaviour.
      reporter: ["text", "lcov"],
    },
  },
});
