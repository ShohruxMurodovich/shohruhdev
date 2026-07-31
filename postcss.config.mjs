/**
 * Tailwind CSS v4 runs as a PostCSS plugin and needs no config file of its own —
 * theme configuration lives in CSS via @theme (see src/styles/theme.css).
 * There is deliberately no tailwind.config.ts in this project.
 */
const config = {
  plugins: ["@tailwindcss/postcss"],
};

export default config;
