"use client";

import { useMemo, useState } from "react";
import {
  Actions,
  CodeArea,
  CopyButton,
  DownloadButton,
  ErrorNote,
  NumberField,
  Panel,
  SplitPane,
  Toggle,
} from "@/features/playground/shell";
import { Button } from "@/components/ui/button";
import {
  byteLength,
  describeShape,
  formatJson,
  measure,
  minifyJson,
  parseJson,
} from "./logic";

const sample = `{"name":"shohruhdev","versions":{"next":"16.2.12","go":"1.25"},"tools":["json","jwt","regex"],"active":true,"deployed":null}`;

export function Tool() {
  const [source, setSource] = useState(sample);
  const [indent, setIndent] = useState(2);
  const [sortKeys, setSortKeys] = useState(false);
  const [minified, setMinified] = useState(false);

  /**
   * Derived on every render rather than held in state.
   *
   * The alternative — an `output` state updated in an effect — is two sources of
   * truth for one value, and it renders one frame of stale output after every
   * keystroke. `useMemo` here is a cache, not a correctness device.
   */
  const result = useMemo(
    () =>
      minified ? minifyJson(source, sortKeys) : formatJson(source, { indent, sortKeys }),
    [source, indent, sortKeys, minified],
  );

  const stats = useMemo(() => {
    const parsed = parseJson(source);
    if (!parsed.ok) return undefined;
    const { nodes, depth } = measure(parsed.value);
    return {
      shape: describeShape(parsed.value),
      nodes,
      depth,
      input: byteLength(source),
    };
  }, [source]);

  return (
    <div className="flex flex-col gap-6">
      <Actions>
        <NumberField
          label="Indent"
          value={indent}
          onChange={setIndent}
          min={0}
          max={8}
          className="w-24"
        />
        <div className="flex flex-col gap-2 pb-2">
          <Toggle label="Sort keys" checked={sortKeys} onChange={setSortKeys} />
          <Toggle label="Minify" checked={minified} onChange={setMinified} />
        </div>
        <div className="ml-auto flex gap-2 pb-1">
          <Button variant="secondary" size="sm" onClick={() => setSource(sample)}>
            Reset
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setSource("")}>
            Clear
          </Button>
        </div>
      </Actions>

      <SplitPane>
        <Panel title="Input">
          <CodeArea
            label="JSON input"
            value={source}
            onChange={setSource}
            placeholder="Paste JSON here"
            invalid={!result.ok && source.trim() !== ""}
          />
          {stats && (
            <p className="text-xs text-subtle-foreground">
              {stats.shape} · {stats.nodes.toLocaleString("en-GB")} nodes · depth{" "}
              {stats.depth} · {stats.input.toLocaleString("en-GB")} bytes
            </p>
          )}
        </Panel>

        <Panel
          title="Output"
          actions={
            result.ok && (
              <>
                <CopyButton value={result.value} />
                <DownloadButton
                  value={result.value}
                  filename="formatted.json"
                  mimeType="application/json"
                />
              </>
            )
          }
        >
          {result.ok ? (
            <>
              <CodeArea label="Formatted JSON" value={result.value} readOnly />
              <p className="text-xs text-subtle-foreground">
                {result.bytes.toLocaleString("en-GB")} bytes
                {stats && result.bytes !== stats.input && (
                  <>
                    {" "}
                    ({result.bytes > stats.input ? "+" : ""}
                    {(result.bytes - stats.input).toLocaleString("en-GB")})
                  </>
                )}
              </p>
            </>
          ) : (
            <div className="flex flex-col gap-3">
              <ErrorNote>
                {result.error.message}
                {result.error.excerpt !== "" && (
                  <>
                    {" "}
                    <span className="text-muted-foreground">
                      Line {result.error.line}, column {result.error.column}.
                    </span>
                  </>
                )}
              </ErrorNote>

              {/*
                The offending line with a caret under it. This is the whole reason
                this tool exists rather than a `JSON.parse` in the console: an
                engine's "position 1847" is not something anyone can act on.
              */}
              {result.error.excerpt !== "" && (
                <pre className="overflow-x-auto rounded-lg border border-border bg-inset px-3 py-2 font-mono text-xs leading-relaxed text-muted-foreground [tab-size:2]">
                  <code>
                    {result.error.excerpt}
                    {"\n"}
                    <span className="text-danger-text">{result.error.pointer}</span>
                  </code>
                </pre>
              )}
            </div>
          )}
        </Panel>
      </SplitPane>
    </div>
  );
}
