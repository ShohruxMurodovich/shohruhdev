import { defineConfig, globalIgnores } from "eslint/config";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";

export default defineConfig([
  ...nextVitals,
  ...nextTs,

  globalIgnores([".next/**", "out/**", "build/**", "next-env.d.ts", "node_modules/**"]),

  {
    name: "shohruhdev/rules",
    rules: {
      // An unused variable is usually a leftover; an unused arg prefixed with _
      // is deliberate (satisfying a signature).
      "@typescript-eslint/no-unused-vars": [
        "error",
        { argsIgnorePattern: "^_", varsIgnorePattern: "^_", caughtErrorsIgnorePattern: "^_" },
      ],
      // Type-only imports are erased at compile time. Marking them keeps them out
      // of the runtime bundle and prevents accidental side-effect imports.
      "@typescript-eslint/consistent-type-imports": [
        "warn",
        { prefer: "type-imports", fixStyle: "inline-type-imports" },
      ],
    },
  },

  {
    // Motion bundle discipline.
    //
    // Importing `motion` (the component namespace) pulls the full ~34 KB runtime
    // into whatever chunk touches it — and if that chunk is shared, every page
    // pays for it. `m` from motion/react-m is the tree-shakeable form, loaded
    // through LazyMotion. This rule is what stops the distinction eroding: it is
    // invisible in review and only shows up in a bundle report.
    name: "shohruhdev/motion-bundle-discipline",
    files: ["src/**/*.{ts,tsx}"],
    ignores: ["src/components/motion/**"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          paths: [
            {
              name: "motion/react",
              importNames: ["motion"],
              message:
                "Import `m` from 'motion/react-m' instead — `motion` drags the full ~34 KB runtime into the shared chunk. Wrap in LazyMotion (see components/motion/MotionProvider). Hooks like useReducedMotion are fine from motion/react.",
            },
            {
              name: "framer-motion",
              message: "Use the `motion` package (v12+), not the legacy framer-motion name.",
            },
          ],
        },
      ],
    },
  },

  {
    // Build scripts run in Node, not in a browser.
    //
    // This config is aimed at application code, so nothing in it declares Node's
    // globals. `process` and `console` in scripts/ would therefore read as
    // undefined identifiers, and `eslint .` would fail on the bundle-budget gate
    // for using the runtime it is written for.
    //
    // The globals are listed literally rather than pulled from the `globals`
    // package, which is not a dependency here and is not worth adding for two
    // names.
    name: "shohruhdev/scripts",
    files: ["scripts/**/*.mjs"],
    languageOptions: {
      ecmaVersion: "latest",
      sourceType: "module",
      globals: { process: "readonly", console: "readonly" },
    },
  },

  {
    // Tests may reach anywhere and use non-null assertions on fixtures.
    name: "shohruhdev/tests",
    files: ["tests/**/*.ts", "src/**/*.test.{ts,tsx}"],
    rules: {
      "no-restricted-imports": "off",
      "@typescript-eslint/no-non-null-assertion": "off",
    },
  },
]);
