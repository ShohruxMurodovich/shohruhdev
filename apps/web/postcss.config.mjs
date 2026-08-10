/**
 * PostCSS config — Tailwind v4 only.
 *
 * Tailwind v4 runs as a PostCSS plugin and needs no config file of its own; theme
 * configuration lives in CSS via `@theme` (see src/styles/theme.css). There is
 * deliberately no tailwind.config.ts in this project.
 *
 * This is the only PostCSS config in the repo. An identical copy used to sit at the
 * workspace root; it was removed because two configs for one app is redundant, and
 * Turbopack resolves this file from the project root before the CSS file's own
 * directory (see the `turbopackLocalPostcssConfig` flag), so a root copy silently
 * takes precedence over an app-level one in a monorepo.
 *
 * Note for anyone chasing `Can't resolve '../styles/theme.css'` in the dev server log:
 * that error is NOISE, not a broken build. Turbopack tries a webpack-compatible
 * resolution pass for the `@import`s in globals.css, which fails because it bases the
 * lookup on the project root rather than the importing file — and then resolves them
 * correctly through its own path. The compiled CSS is complete either way; verified by
 * checking that the emitted dev chunk contains the theme tokens (39 KB,
 * `#006295` present) and that `next build` output does too.
 */
const config = {
  plugins: ["@tailwindcss/postcss"],
};

export default config;
