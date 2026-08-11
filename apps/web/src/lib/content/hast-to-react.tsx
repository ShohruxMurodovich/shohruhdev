import type { ReactElement } from "react";
import type { Root as HastRoot } from "hast";
import { Fragment, jsx, jsxs } from "react/jsx-runtime";
import { toJsxRuntime } from "hast-util-to-jsx-runtime";

import { proseComponents } from "@/components/mdx/components";

/**
 * Convert a sanitised hast tree to React elements.
 *
 * Exported so the admin's preview can run this half in the browser, on a tree the
 * server sanitised. Safe to call on the client precisely BECAUSE the tree was
 * sanitised on the server — this step maps tag names to components and does not
 * decide what is allowed.
 */
export function hastToReact(tree: HastRoot): ReactElement {
  return (
    toJsxRuntime(tree, {
      Fragment,
      jsx,
      jsxs,
      components: proseComponents,
      // Element props arrive as React props (className, htmlFor) rather than as
      // HTML attribute names, which is what lets the component map above be
      // ordinary React components.
      elementAttributeNameCase: "react",
      stylePropertyNameCase: "dom",
    }) as ReactElement
  );
}

/** Re-exported so a caller needs one import for the tree type and the converter. */
export type { Root as HastRoot } from "hast";
