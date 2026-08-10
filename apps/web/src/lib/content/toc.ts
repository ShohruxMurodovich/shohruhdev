import type { Root } from "hast";
import { toString } from "hast-util-to-string";
import { visit } from "unist-util-visit";

/**
 * Table-of-contents extraction, as a rehype plugin.
 *
 * Reading the headings out of the rendered tree rather than out of the Markdown
 * source, which is the whole reason this is a plugin and not a regex over the raw
 * text. By this point `rehype-slug` has assigned every heading its id, so the entry
 * and the anchor it links to cannot disagree — a source-scanning implementation has
 * to reimplement the slugging algorithm and gets it wrong the first time a heading
 * contains a colon, an emoji, or a duplicate title.
 */

/** One entry in the table of contents. */
export type TocEntry = {
  /** The heading's id, matching the element rehype-slug produced. */
  id: string;
  /** The heading's visible text, with any inline markup flattened away. */
  text: string;
  /** 2 or 3. */
  depth: 2 | 3;
};

/**
 * Collect h2 and h3 headings into `into`.
 *
 * The array is passed IN rather than returned, because `@mdx-js/mdx`'s `evaluate`
 * resolves to the compiled module's exports and gives a caller no access to the
 * vfile a plugin would normally attach data to. A caller-owned array is the
 * mechanism that works for both the MDX and the Markdown pipeline, and each call
 * site allocates a fresh one, so nothing is shared between renders.
 *
 * h1 is excluded because the page owns it — the article title is rendered by the
 * layout, and a body h1 would be a second top-level heading in the document
 * outline. h4 and below are excluded because a contents list that deep stops being
 * navigation and becomes a second copy of the article.
 */
export function rehypeCollectToc(options: { into: TocEntry[] }) {
  return (tree: Root) => {
    visit(tree, "element", (node) => {
      const depth = node.tagName === "h2" ? 2 : node.tagName === "h3" ? 3 : undefined;
      if (depth === undefined) return;

      const id = typeof node.properties?.id === "string" ? node.properties.id : "";
      // A heading with no id cannot be linked to, so listing it would produce an
      // entry that does nothing when clicked. Skipped rather than rendered dead.
      if (!id) return;

      const text = toString(node).trim();
      if (!text) return;

      options.into.push({ id, text, depth });
    });
  };
}
