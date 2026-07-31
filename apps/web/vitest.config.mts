import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import { fileURLToPath } from "node:url";

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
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
    include: ["tests/**/*.test.ts", "src/**/*.test.{ts,tsx}"],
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
