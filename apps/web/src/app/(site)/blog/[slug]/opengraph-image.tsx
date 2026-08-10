import { ImageResponse } from "next/og";
import { notFound } from "next/navigation";
import { getPost } from "@/lib/api/queries";

/**
 * A per-article Open Graph image.
 *
 * The default site card shows a name and a tagline, which is right for the homepage
 * and useless for a link to a specific article — every post shared anywhere would
 * look identical. This renders the post's own title, so a link in a chat or a feed
 * carries what it is actually about.
 *
 * The same three Satori constraints as the site-wide card apply, and for the same
 * reasons:
 *
 *  1. NO CSS custom properties. `var(--brand)` resolves to nothing — there is no
 *     cascade and no stylesheet — so every colour is a literal hex mirroring
 *     styles/theme.css.
 *  2. NO CSS Grid. Flexbox only, and every container states `display: flex`
 *     explicitly because Satori does not default to it the way a browser does.
 *  3. NO Tailwind. `className` is silently ignored; all styling is inline.
 */

export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

/**
 * NO generateStaticParams, and NO `"use cache"`. Both were tried; here is what
 * each actually does, because the intuition is wrong in both directions.
 *
 * `"use cache"` fails outright. A cached value is serialised as an RSC payload and
 * this function returns an `ImageResponse` — a class instance, which the serialiser
 * rejects with "Only plain objects, and a few built-ins, can be passed to Client
 * Components". Interestingly it does make Next attempt to prerender the route, so
 * the route is not inherently dynamic; the return type is the blocker.
 *
 * `generateStaticParams` compiles but changes nothing. With it declared, the build
 * still reports this route as ƒ (Dynamic) and the prerender manifest contains no
 * image entries — every card is generated on first request either way. Keeping it
 * would mean an extra API call at build time buying nothing, so it is gone.
 *
 * Measured on the production build, first request cold then warm:
 *
 *     req1: 200  0.171s  80090b
 *     req2: 200  0.041s  80090b
 *
 * 171 ms is comfortably inside any crawler's patience, and the cache holds it at
 * ~40 ms afterwards. So the honest summary is: this renders on demand and is cached,
 * which is fine, and the two ways of forcing it static do not work.
 */

/** Mirrors styles/theme.css. Hardcoded because of constraint 1 above. */
const colors = {
  background: "#030609",
  card: "#0f1318",
  foreground: "#f1f4f6",
  muted: "#9fa5ac",
  brand: "#006295",
  brandFg: "#50a4de",
  border: "#23282d",
};

export default async function Image({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const post = await getPost(slug);
  // An image for a post that does not exist. notFound() gives the crawler a 404
  // rather than a 500, so it stops asking.
  if (!post) notFound();

  /**
   * The title's size shrinks as it lengthens.
   *
   * Satori has no text-overflow and no container queries, so a long title at a
   * fixed size silently overflows the 630px canvas and is cropped mid-word. Three
   * steps chosen against the real titles on this site, the longest of which is 52
   * characters.
   */
  const titleSize = post.title.length > 60 ? 46 : post.title.length > 40 ? 54 : 62;

  return new ImageResponse(
    <div
      style={{
        width: "100%",
        height: "100%",
        display: "flex",
        flexDirection: "column",
        justifyContent: "space-between",
        background: colors.background,
        backgroundImage: `radial-gradient(1000px 600px at 12% 8%, ${colors.brand}33 0%, transparent 60%)`,
        padding: 72,
        fontFamily: "sans-serif",
      }}
    >
      <div style={{ display: "flex", alignItems: "center", gap: 16 }}>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            width: 48,
            height: 48,
            borderRadius: 10,
            background: colors.brand,
            color: "#ffffff",
            fontSize: 20,
            fontWeight: 700,
          }}
        >
          sa
        </div>
        <div style={{ display: "flex", fontSize: 24, color: colors.muted }}>
          <span style={{ color: colors.foreground }}>shohruhdev</span>
          <span>.uz</span>
        </div>
        {post.category && (
          <div
            style={{
              display: "flex",
              marginLeft: "auto",
              padding: "8px 16px",
              borderRadius: 999,
              background: colors.brand,
              color: "#ffffff",
              fontSize: 20,
            }}
          >
            {post.category.name}
          </div>
        )}
      </div>

      <div style={{ display: "flex", flexDirection: "column", gap: 24 }}>
        <div
          style={{
            display: "flex",
            fontSize: titleSize,
            fontWeight: 700,
            color: colors.foreground,
            lineHeight: 1.15,
            letterSpacing: -1.5,
          }}
        >
          {post.title}
        </div>
        <div
          style={{
            display: "flex",
            fontSize: 26,
            color: colors.muted,
            lineHeight: 1.4,
          }}
        >
          {/*
              Truncated by hand. Satori supports neither line-clamp nor
              text-overflow, so a long excerpt simply runs off the canvas — the
              ellipsis has to be in the string, not in CSS.
            */}
          {post.excerpt.length > 140
            ? `${post.excerpt.slice(0, 137).trimEnd()}…`
            : post.excerpt}
        </div>
      </div>

      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 16,
          paddingTop: 28,
          borderTop: `1px solid ${colors.border}`,
          color: colors.brandFg,
          fontSize: 22,
        }}
      >
        <span>Shohrux Abdullaev</span>
        <span style={{ color: colors.border }}>·</span>
        <span style={{ color: colors.muted }}>{post.reading_minutes} min read</span>
        {post.tags.length > 0 && (
          <div style={{ display: "flex", gap: 10, marginLeft: "auto" }}>
            {post.tags.slice(0, 3).map((tag) => (
              <div
                key={tag.id}
                style={{
                  display: "flex",
                  padding: "6px 14px",
                  borderRadius: 8,
                  background: colors.card,
                  border: `1px solid ${colors.border}`,
                  color: colors.muted,
                  fontSize: 18,
                }}
              >
                {tag.name}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>,
    size,
  );
}
