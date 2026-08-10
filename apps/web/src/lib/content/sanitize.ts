import type { Root as HastRoot } from "hast";
import type { Root as MdastRoot } from "mdast";
import { defaultSchema, type Options as SanitizeSchema } from "rehype-sanitize";
import { visit } from "unist-util-visit";

/**
 * The allowlist applied to database-authored content, and the plugin that makes
 * raw HTML visible instead of silent.
 *
 * Everything in this file exists because the input is UNTRUSTED. A post whose body
 * came out of Postgres was written through an admin panel, and the threat model is
 * not "the author is malicious" — it is "something that can write a row is not
 * necessarily the author". See the article at
 * /blog/mdx-from-a-database-is-remote-code-execution.
 */

/**
 * The sanitisation schema: GitHub's default, narrowed.
 *
 * Starting from `defaultSchema` rather than an empty allowlist is deliberate. It is
 * the schema GitHub uses on user-authored comments, it has had far more adversarial
 * attention than anything written here would get, and every deviation below is a
 * REMOVAL. Building up from nothing tends to produce an allowlist that grows a
 * little every time a feature is missing, which is how an allowlist becomes a
 * denylist by accident.
 */
export const sanitizeSchema: SanitizeSchema = {
  ...defaultSchema,

  /**
   * URL schemes, narrowed from the default's nine to three.
   *
   * The default permits `irc:`, `xmpp:`, `ircs:` and others that no article here
   * will ever use. `javascript:` and `data:` were never in it — that is the part
   * that matters — but a scheme nobody needs is attack surface with no upside.
   */
  protocols: {
    ...defaultSchema.protocols,
    href: ["http", "https", "mailto"],
    src: ["http", "https"],
  },

  attributes: {
    ...defaultSchema.attributes,

    /**
     * `className` on `code` is kept because the fence's language rides on it
     * (`language-go`), and the highlighter needs it. The default schema already
     * constrains the value to `^language-`, so an arbitrary class cannot be
     * smuggled through a code fence.
     */
    code: [...(defaultSchema.attributes?.code ?? [])],

    /**
     * Images keep alt text and dimensions. `alt` in particular must survive: an
     * image whose alt attribute is stripped is an accessibility failure created by
     * the sanitiser itself.
     */
    img: ["src", "alt", "title", "width", "height", "loading"],

    /**
     * No `target` and no `rel` from the source. Both are added at render time by
     * the link component, which decides from the href whether the link is external
     * — so a stored `target="_blank"` without `rel="noopener"` cannot be authored.
     */
    a: ["href", "title"],
  },

  /**
   * `style` is absent everywhere, and that is a decision with an ordering
   * consequence: the highlighter runs AFTER this plugin, so Shiki's inline colour
   * variables are added to a tree that has already been sanitised and are never
   * subject to it. Allowing `style` here would let a stored post set
   * `position:fixed;inset:0` and cover the page.
   */
  tagNames: (defaultSchema.tagNames ?? []).filter(
    // No `input`. The default schema allows a disabled checkbox for GFM task
    // lists; a form control inside prose is not worth the surface, and an
    // unchecked box renders perfectly well as a `-` bullet.
    (tag) => tag !== "input",
  ),
};

/**
 * Turn raw HTML into visible text rather than dropping it.
 *
 * `remark-rehype` discards `html` nodes by default, which is safe and silent — and
 * silence is the problem. An author who pastes a `<div>` into the editor sees it
 * vanish with no explanation and files a bug, or worse, concludes the field is
 * "broken" and asks for the renderer to be changed.
 *
 * Converting to a text node makes the failure legible: the markup appears on the
 * page as characters, obviously inert, and the author can see exactly what was not
 * interpreted. It is also the behaviour the project's other Markdown renderer
 * already has, so the two agree.
 *
 * This runs on MDAST, before the tree becomes HAST — at which point an `html` node
 * is a string, not parsed markup, so there is nothing here that can execute.
 */
export function remarkHtmlAsText() {
  return (tree: MdastRoot) => {
    visit(tree, "html", (node, index, parent) => {
      if (!parent || index === undefined) return;
      parent.children[index] = { type: "text", value: node.value };
    });
  };
}

/**
 * Mark external links so the renderer can add `rel` and `target`.
 *
 * Done as a tree pass rather than in the `a` component because the component
 * receives props, and deciding "is this external" from an href on every render is
 * work repeated per link per render for an answer that cannot change.
 */
export function rehypeMarkExternalLinks(options: { siteOrigin: string }) {
  return (tree: HastRoot) => {
    visit(tree, "element", (node) => {
      if (node.tagName !== "a") return;

      const href = node.properties?.href;
      if (typeof href !== "string") return;

      if (isExternal(href, options.siteOrigin)) {
        node.properties = {
          ...node.properties,
          target: "_blank",
          // noopener closes the reverse-tabnabbing hole where the opened page can
          // rewrite window.opener.location. noreferrer additionally withholds the
          // Referer header. Modern browsers imply noopener for target=_blank, but
          // "modern" is doing load-bearing work in that sentence.
          rel: "noopener noreferrer",
        };
      }
    });
  };
}

/** Whether an href points somewhere other than this site. */
function isExternal(href: string, siteOrigin: string): boolean {
  // Fragments and root-relative paths are internal by construction and would throw
  // if handed to the URL parser without a base.
  if (href.startsWith("#") || href.startsWith("/")) return false;

  try {
    return new URL(href, siteOrigin).origin !== new URL(siteOrigin).origin;
  } catch {
    // An unparseable href reached this point despite sanitisation, which should
    // be impossible. Treated as external, because the conservative answer for an
    // href nobody can classify is the one that adds `noreferrer`.
    return true;
  }
}
