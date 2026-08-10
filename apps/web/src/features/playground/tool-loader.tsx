"use client";

import dynamic from "next/dynamic";
import type { ComponentType } from "react";
import { Skeleton } from "@/components/ui";

/**
 * Maps a slug to its implementation, lazily.
 *
 * ── WHY THIS FILE IS A CLIENT COMPONENT ──
 *
 * `next/dynamic` with `ssr: false` throws inside a Server Component. The `[tool]`
 * route is a Server Component — it needs to be, for metadata and prerendering — so
 * a small client launcher has to own the `dynamic()` calls. That is the entire job
 * of this file.
 *
 * ── WHY ssr: false ──
 *
 * Every tool runs entirely in the browser. Server-rendering them would produce an
 * empty shell (there is no input yet) and would put the tool's code in the server
 * bundle for no benefit. More importantly it makes the client-only guarantee
 * structural rather than aspirational: with `ssr: false` these modules never
 * execute on a server, so there is no server-side code path that could see a
 * visitor's input even by accident.
 *
 * ── WHY A STATIC MAP RATHER THAN import(`./tools/${slug}/ui`) ──
 *
 * A template-literal import makes the bundler build a context module covering
 * everything the pattern could match, which defeats the splitting. Thirteen
 * explicit thunks are thirteen explicit chunks; the map itself is a few hundred
 * bytes of arrow functions.
 */

/** The props every tool component accepts. Currently none — they are self-contained. */
type ToolComponent = ComponentType<Record<string, never>>;

/**
 * The loading placeholder.
 *
 * Sized to roughly the height of a loaded tool so the page does not jump when the
 * chunk arrives — a skeleton that is much shorter than its content is a layout
 * shift dressed up as a spinner.
 */
function ToolSkeleton() {
  return (
    <div className="flex flex-col gap-4">
      <Skeleton className="h-10 w-full rounded-lg" />
      <Skeleton className="h-64 w-full rounded-xl" />
    </div>
  );
}

const loading = () => <ToolSkeleton />;

const registry: Record<string, ToolComponent> = {
  "json-formatter": dynamic(
    () => import("@/features/playground/tools/json-formatter/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  "jwt-decoder": dynamic(
    () => import("@/features/playground/tools/jwt-decoder/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  base64: dynamic(
    () => import("@/features/playground/tools/base64/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  uuid: dynamic(() => import("@/features/playground/tools/uuid/ui").then((m) => m.Tool), {
    ssr: false,
    loading,
  }),
  "regex-tester": dynamic(
    () => import("@/features/playground/tools/regex-tester/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  "markdown-preview": dynamic(
    () => import("@/features/playground/tools/markdown-preview/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  "cron-parser": dynamic(
    () => import("@/features/playground/tools/cron-parser/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  "sql-formatter": dynamic(
    () => import("@/features/playground/tools/sql-formatter/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  "color-converter": dynamic(
    () => import("@/features/playground/tools/color-converter/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  "password-generator": dynamic(
    () => import("@/features/playground/tools/password-generator/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  "hash-generator": dynamic(
    () => import("@/features/playground/tools/hash-generator/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  "timestamp-converter": dynamic(
    () =>
      import("@/features/playground/tools/timestamp-converter/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
  "qr-generator": dynamic(
    () => import("@/features/playground/tools/qr-generator/ui").then((m) => m.Tool),
    { ssr: false, loading },
  ),
};

export function ToolLoader({ slug }: { slug: string }) {
  const Tool = registry[slug];

  // The route already 404s on an unknown slug, so this branch is unreachable from
  // a URL. It exists for the case that actually happens: a tool added to the
  // registry and not to this map, which would otherwise render a blank page.
  if (!Tool) {
    return (
      <p className="rounded-lg border border-dashed border-border-control px-4 py-8 text-center text-sm text-muted-foreground">
        This tool is registered but not wired up. That is a bug — please report it.
      </p>
    );
  }

  return <Tool />;
}
