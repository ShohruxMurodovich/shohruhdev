import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

/**
 * Merge class names, resolving Tailwind conflicts so the last one wins.
 *
 * clsx alone would produce `"px-2 px-4"` and let CSS source order decide — which
 * means a component's default padding can silently beat the override a caller
 * passed in. twMerge collapses conflicting utilities to the final value, which is
 * what makes `<Button className="px-6" />` actually work.
 */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

/**
 * Format a date for display.
 *
 * Explicit UTC timezone. Without it the server renders in the container's zone
 * and the client in the visitor's, so a date near midnight hydrates to a
 * different string than it rendered — a React hydration mismatch that appears
 * only for some visitors at some hours, which is miserable to reproduce.
 */
export function formatDate(
  date: string | Date,
  opts: Intl.DateTimeFormatOptions = { year: "numeric", month: "long", day: "numeric" },
): string {
  const d = typeof date === "string" ? new Date(date) : date;
  if (Number.isNaN(d.getTime())) return "";
  return new Intl.DateTimeFormat("en-GB", { timeZone: "UTC", ...opts }).format(d);
}

/** Format a month and year, e.g. "Mar 2026" — for résumé and timeline entries. */
export function formatMonthYear(date: string | Date): string {
  return formatDate(date, { year: "numeric", month: "short" });
}

/**
 * Render an employment or education period, with "Present" for an open end.
 *
 * A null end date means current, which is why it is nullable rather than
 * defaulted to today: "Mar 2026 — Jul 2026" for a current role would be wrong.
 */
export function formatPeriod(start: string | Date, end?: string | Date | null): string {
  const from = formatMonthYear(start);
  return end ? `${from} — ${formatMonthYear(end)}` : `${from} — Present`;
}

/**
 * Compact number formatting: 2847 → "2.8K".
 *
 * For stat counters, where the exact figure is less useful than the magnitude and
 * a six-digit number would break the layout.
 */
export function formatCompact(n: number): string {
  return new Intl.NumberFormat("en", {
    notation: "compact",
    maximumFractionDigits: 1,
  }).format(n);
}

/** Thousands-separated number, for figures where precision matters. */
export function formatNumber(n: number): string {
  return new Intl.NumberFormat("en-GB").format(n);
}

/**
 * Slugify a string for URLs.
 *
 * Mirrors the `is_valid_slug` CHECK constraint in the database: lowercase
 * alphanumerics separated by single hyphens, no leading or trailing hyphen. The
 * two must agree, or the admin form generates a slug the database then rejects
 * with an opaque constraint error.
 */
export function slugify(input: string): string {
  return input
    .toLowerCase()
    .normalize("NFKD") // decompose accents so they can be stripped
    .replace(/[̀-ͯ]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 200);
}

/**
 * Extract the host from a URL for display.
 *
 * Returns the input unchanged if it will not parse — a malformed link should
 * render as-is rather than throw and take out the whole page.
 */
export function displayHost(url: string): string {
  try {
    return new URL(url).host.replace(/^www\./, "");
  } catch {
    return url;
  }
}

/**
 * Clamp a number into a range. Used by progress bars and skill meters, where an
 * out-of-range value would render a bar wider than its container.
 */
export function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), max);
}

/** Absolute URL against the site origin — required for OG tags and JSON-LD. */
export function absoluteUrl(path: string, siteUrl: string): string {
  return new URL(path, siteUrl).toString();
}
