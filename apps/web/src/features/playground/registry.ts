import type { LucideIcon } from "lucide-react";
import {
  Binary,
  Braces,
  CalendarClock,
  Clock,
  Database,
  Fingerprint,
  Hash,
  KeyRound,
  Palette,
  QrCode,
  Regex,
  ShieldCheck,
  Type,
} from "lucide-react";

/**
 * The playground's tool catalogue — METADATA ONLY.
 *
 * Nothing here imports a tool's implementation. That is the entire point: this
 * module is pulled into the index page, the `[tool]` route, `generateStaticParams`,
 * the sitemap and the metadata pass, and if it reached the implementations then
 * every one of those would bundle all thirteen tools.
 *
 * The implementations are reached through `tool-loader.tsx`, which maps each slug
 * to a `dynamic()` import and therefore to its own chunk. Splitting the catalogue
 * from the code is what keeps `/playground/uuid` from shipping a QR encoder.
 */

export type ToolMeta = {
  slug: string;
  name: string;
  /** One line, shown on the card and under the title. */
  tagline: string;
  /** Longer copy for the page's meta description. */
  description: string;
  icon: LucideIcon;
  /** Grouping for the index page. */
  group: ToolGroup;
  /** Extra search terms, for the index filter and for SEO. */
  keywords: string[];
};

export type ToolGroup = "encoding" | "text" | "generate" | "time" | "design";

export const toolGroups: { id: ToolGroup; name: string }[] = [
  { id: "encoding", name: "Encoding & tokens" },
  { id: "text", name: "Text & data" },
  { id: "generate", name: "Generators" },
  { id: "time", name: "Time" },
  { id: "design", name: "Design" },
];

export const tools: ToolMeta[] = [
  {
    slug: "json-formatter",
    name: "JSON formatter",
    tagline: "Format, minify and sort — with the error pointing at the character.",
    description:
      "Format or minify JSON, optionally sorting keys. Parse errors report the line, column and surrounding text rather than a bare offset.",
    icon: Braces,
    group: "text",
    keywords: ["json", "pretty print", "beautify", "minify", "validate"],
  },
  {
    slug: "jwt-decoder",
    name: "JWT decoder",
    tagline: "Reads the header and claims. Never asks for your secret.",
    description:
      "Decode a JSON Web Token's header and payload, with expiry and not-before checked against your clock. Decoding is not verification, and this tool never accepts a signing key.",
    icon: ShieldCheck,
    group: "encoding",
    keywords: ["jwt", "token", "bearer", "claims", "jose", "auth"],
  },
  {
    slug: "base64",
    name: "Base64",
    tagline: "Standard and URL-safe, Unicode-correct in both directions.",
    description:
      "Encode and decode Base64 and base64url. Uses TextEncoder rather than btoa, so emoji and non-Latin scripts survive the round trip.",
    icon: Binary,
    group: "encoding",
    keywords: ["base64", "base64url", "encode", "decode", "atob", "btoa"],
  },
  {
    slug: "uuid",
    name: "UUID",
    tagline: "Generate v4 and v7 — and inspect one you already have.",
    description:
      "Generate UUIDv4 and the time-ordered UUIDv7, in bulk. Paste an existing UUID to read back its version, variant and — for v7 — the timestamp encoded in it.",
    icon: Fingerprint,
    group: "generate",
    keywords: ["uuid", "guid", "v4", "v7", "identifier", "ulid"],
  },
  {
    slug: "regex-tester",
    name: "Regex tester",
    tagline: "Runs in a Worker, so a runaway pattern cannot freeze the page.",
    description:
      "Test a regular expression against sample text with match positions, capture groups and named groups. Execution happens in a Web Worker with a watchdog, so catastrophic backtracking is terminated instead of hanging the tab.",
    icon: Regex,
    group: "text",
    keywords: ["regex", "regexp", "pattern", "match", "capture group"],
  },
  {
    slug: "markdown-preview",
    name: "Markdown preview",
    tagline: "The same renderer the site uses for untrusted content.",
    description:
      "Preview Markdown as you type. Rendered through the project's own sanitising renderer — the one used for database-authored content — so raw HTML shows as text rather than executing.",
    icon: Type,
    group: "text",
    keywords: ["markdown", "md", "preview", "commonmark"],
  },
  {
    slug: "cron-parser",
    name: "Cron parser",
    tagline: "Explains the expression in English and lists the next runs.",
    description:
      "Parse a five-field cron expression, describe it in plain English, and compute the next occurrences. Supports ranges, steps, lists and the usual @-shorthands.",
    icon: CalendarClock,
    group: "time",
    keywords: ["cron", "crontab", "schedule", "next run"],
  },
  {
    slug: "sql-formatter",
    name: "SQL formatter",
    tagline: "Keyword-aware indentation, no 3 MB dependency.",
    description:
      "Format SQL with clause-aware line breaks and indentation. Hand-written tokeniser: string literals, dollar-quoting and comments are left exactly as written.",
    icon: Database,
    group: "text",
    keywords: ["sql", "postgres", "format", "beautify", "query"],
  },
  {
    slug: "color-converter",
    name: "Colour converter",
    tagline: "hex ⇄ RGB ⇄ OKLCH, with the contrast ratios that matter.",
    description:
      "Convert between hex, RGB, HSL and OKLCH, and read the WCAG contrast ratio against black and white. The same arithmetic that decided this site's accent palette.",
    icon: Palette,
    group: "design",
    keywords: ["color", "colour", "hex", "rgb", "oklch", "contrast", "wcag"],
  },
  {
    slug: "password-generator",
    name: "Password generator",
    tagline: "crypto.getRandomValues, with the entropy stated in bits.",
    description:
      "Generate passwords and passphrases from the platform CSPRNG, never Math.random. Reports actual entropy in bits so the strength claim is arithmetic rather than a coloured bar.",
    icon: KeyRound,
    group: "generate",
    keywords: ["password", "passphrase", "random", "entropy", "secure"],
  },
  {
    slug: "hash-generator",
    name: "Hash generator",
    tagline: "SHA-1 through SHA-512 via Web Crypto. No MD5, deliberately.",
    description:
      "Compute SHA-1, SHA-256, SHA-384 and SHA-512 digests using the platform's SubtleCrypto. MD5 is absent on purpose — it is broken, and offering it invites its use.",
    icon: Hash,
    group: "encoding",
    keywords: ["hash", "sha256", "sha512", "digest", "checksum", "md5"],
  },
  {
    slug: "timestamp-converter",
    name: "Timestamp converter",
    tagline: "Seconds or milliseconds, detected rather than guessed at.",
    description:
      "Convert between Unix timestamps and human dates in UTC and your local zone, with the seconds-versus-milliseconds ambiguity resolved by magnitude.",
    icon: Clock,
    group: "time",
    keywords: ["timestamp", "unix", "epoch", "iso 8601", "date", "utc"],
  },
  {
    slug: "qr-generator",
    name: "QR generator",
    tagline: "Rendered as SVG, so it stays sharp and follows the theme.",
    description:
      "Generate a QR code from text or a URL, at four error-correction levels. Output is SVG rather than a canvas bitmap, so it scales losslessly and can be downloaded.",
    icon: QrCode,
    group: "generate",
    keywords: ["qr", "qr code", "barcode", "svg"],
  },
];

/** Look up a tool by slug. */
export function findTool(slug: string): ToolMeta | undefined {
  return tools.find((tool) => tool.slug === slug);
}

/** Every slug, for generateStaticParams and the sitemap. */
export const toolSlugs = tools.map((tool) => tool.slug);
