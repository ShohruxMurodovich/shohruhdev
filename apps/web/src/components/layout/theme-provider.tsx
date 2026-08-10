"use client";

import { ThemeProvider as NextThemesProvider } from "next-themes";

/**
 * Theme provider, defaulting to dark.
 *
 * A thin client wrapper so the root layout can stay a Server Component. Importing
 * next-themes directly into layout.tsx would mark the whole layout — and therefore
 * every page — as client.
 */
export function ThemeProvider({ children }: { children: React.ReactNode }) {
  return (
    <NextThemesProvider
      /**
       * `class` strategy, matching the `@custom-variant dark (&:is(.dark *))`
       * declaration in globals.css. Tailwind v4's `dark:` defaults to
       * prefers-color-scheme, so without both halves of this pairing the toggle
       * would change the class and nothing would respond to it.
       */
      attribute="class"
      /**
       * Dark by default, and `enableSystem={false}`.
       *
       * The design system was built and measured on dark — every ratio in
       * theme.css's header is a dark-mode measurement, and light is the derived
       * variant. Respecting the system preference would send a visitor whose OS is
       * light straight to the less-tested theme on first load. Light remains one
       * click away, and next-themes remembers the choice.
       */
      defaultTheme="dark"
      enableSystem={false}
      /**
       * Suppresses the CSS transition that would otherwise animate every colour
       * token during a theme switch. Without it the toggle produces a visible
       * multi-hundred-millisecond wash across the whole page.
       */
      disableTransitionOnChange
      storageKey="shohruhdev-theme"
    >
      {children}
    </NextThemesProvider>
  );
}
