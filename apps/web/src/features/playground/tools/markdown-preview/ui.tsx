"use client";

import { useState } from "react";
import { Markdown } from "@/components/markdown";
import { CodeArea, Note, Panel, SplitPane } from "@/features/playground/shell";
import { Button } from "@/components/ui/button";

/**
 * A Markdown preview built on the site's OWN renderer.
 *
 * `components/markdown.tsx` is the component that renders database-authored
 * content elsewhere on this site — a hand-written renderer that emits React
 * elements, never an HTML string, and escapes raw markup rather than executing it.
 * It has a security test suite of its own.
 *
 * Reusing it here is the honest thing: the preview shows exactly what the site
 * would show, and the tool doubles as a live demonstration of the sanitising path.
 * A second renderer for the preview would be a second thing to keep correct, and
 * the two would eventually disagree.
 */

const sample = `# Not rendered — the page owns h1

This renderer handles **bold**, *italic*, \`inline code\` and [links](https://shohruhdev.uz).

### A heading

- Bullet lists
- With **formatting** inside

1. Numbered lists
2. Also work

Raw HTML is escaped rather than executed:

<script>alert("this renders as text")</script>

<img src=x onerror="alert(1)">

And a \`javascript:\` link keeps its label but loses its href:

[click me](javascript:alert(1))
`;

export function Tool() {
  const [source, setSource] = useState(sample);

  return (
    <div className="flex flex-col gap-6">
      <div className="flex justify-end gap-2">
        <Button variant="secondary" size="sm" onClick={() => setSource(sample)}>
          Example
        </Button>
        <Button variant="ghost" size="sm" onClick={() => setSource("")}>
          Clear
        </Button>
      </div>

      <SplitPane>
        <Panel title="Markdown">
          <CodeArea
            label="Markdown source"
            value={source}
            onChange={setSource}
            rows={20}
            placeholder="Type Markdown here"
          />
        </Panel>

        <Panel title="Preview">
          <div className="prose min-h-[12rem] max-w-none rounded-lg border border-border bg-surface px-4 py-3">
            <Markdown source={source} />
          </div>
        </Panel>
      </SplitPane>

      <Note>
        This is the renderer the site uses for content that came out of the database, not
        a separate preview implementation. It emits React elements directly — there is no
        HTML string anywhere in the pipeline, so{" "}
        <code className="font-mono text-xs">dangerouslySetInnerHTML</code> has nothing to
        be called with. Paste a <code className="font-mono text-xs">&lt;script&gt;</code>{" "}
        tag and watch it render as characters.
      </Note>
    </div>
  );
}
