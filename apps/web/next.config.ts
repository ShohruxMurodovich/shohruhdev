import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  /**
   * Bundles only the modules actually reached at runtime into .next/standalone.
   * Required by the Dockerfile — without it the runtime image would need the whole
   * node_modules tree, several hundred megabytes of which is build-only.
   */
  output: "standalone",

  /**
   * Cache Components — stable in Next 16.0, not experimental.
   *
   * This is the current caching model and it replaces the route-segment configs
   * (`revalidate`, `dynamic`, `fetchCache`) entirely. Three things it buys here:
   *
   * 1. Partial Prerendering by default. The header, footer and page chrome become a
   *    static shell served immediately, while anything genuinely per-request streams
   *    in. There is no `experimental.ppr` flag any more — this is it.
   * 2. `use cache` + `cacheTag` + `cacheLife` are per-function rather than
   *    per-route, so the project list and the GitHub heatmap can have different
   *    lifetimes on the same page. Route-level `revalidate` forced one number for
   *    everything a route touched.
   * 3. Uncached data outside a `<Suspense>` boundary becomes a BUILD ERROR rather
   *    than a silently dynamic route. That is the real win: "why is this page not
   *    static?" stops being an investigation.
   *
   * Two behaviour changes it brings, both handled:
   * - `generateStaticParams` must return at least one param; an empty array now
   *   errors with `empty-generate-static-params`.
   * - Routes are preserved with React `<Activity>` in hidden mode instead of being
   *   unmounted, so component state survives navigation. The mobile nav closes on
   *   pathname change for exactly this reason — it would otherwise reappear open.
   */
  cacheComponents: true,

  /**
   * Statically typed hrefs. `<Link href="/projcts">` becomes a type error instead
   * of a 404 discovered by a visitor.
   */
  typedRoutes: true,

  /**
   * The monorepo root, so file tracing follows symlinks into the pnpm store
   * correctly. Without it, tracing starts at apps/web and misses hoisted
   * dependencies, producing a standalone bundle that fails at runtime with
   * MODULE_NOT_FOUND.
   */
  outputFileTracingRoot: new URL("../..", import.meta.url).pathname,

  reactStrictMode: true,

  // The X-Powered-By header advertises the framework to anyone scanning. Free to
  // remove, no downside.
  poweredByHeader: false,

  images: {
    /**
     * Next 16 changed several image defaults and tightened local-image handling.
     * Setting these explicitly rather than inheriting whatever the current
     * default is keeps behaviour stable across minor upgrades.
     */
    formats: ["image/avif", "image/webp"],

    // Discrete quality values. Next 16 requires an allowlist rather than
    // accepting arbitrary values, which prevents cache-key enumeration.
    qualities: [70, 82, 95],

    // 30 days. The default changed in Next 16; media here is content-addressed
    // via a UUID object key, so a long TTL is safe — a changed image is a new key.
    minimumCacheTTL: 60 * 60 * 24 * 30,

    /**
     * MinIO serves media over presigned or public URLs, so the host must be
     * allowlisted for next/image to optimise it. Configured from env rather than
     * hardcoded because the host differs between local (localhost:9000) and
     * production (media.shohruhdev.uz).
     */
    remotePatterns: [
      {
        protocol: (process.env.MEDIA_PROTOCOL as "http" | "https") ?? "http",
        hostname: process.env.MEDIA_HOSTNAME ?? "localhost",
        port: process.env.MEDIA_PORT ?? "9000",
        pathname: "/**",
      },
    ],
  },

  /**
   * Security headers.
   *
   * Deliberately NOT including a Content-Security-Policy here. A useful CSP for
   * this app needs a per-request nonce (Next injects inline scripts for
   * hydration), which a static header cannot provide — a static CSP would either
   * break hydration or need 'unsafe-inline', which makes it decorative. The CSP
   * lands with the nonce-generating proxy.ts in Phase 2.
   */
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          // Explicitly deny sensors this site never uses, so a compromised
          // dependency cannot silently request them.
          {
            key: "Permissions-Policy",
            value: "camera=(), microphone=(), geolocation=(), payment=()",
          },
        ],
      },
    ];
  },

  experimental: {
    // Import only the icons actually used. lucide-react re-exports ~1,500 icons;
    // without this, a single import can pull a large barrel file into the bundle.
    optimizePackageImports: ["lucide-react", "motion"],
  },
};

export default nextConfig;
