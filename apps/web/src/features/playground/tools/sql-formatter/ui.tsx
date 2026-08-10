"use client";

import { useMemo, useState } from "react";
import {
  Actions,
  CodeArea,
  CopyButton,
  DownloadButton,
  Note,
  NumberField,
  Panel,
  SplitPane,
  Toggle,
} from "@/features/playground/shell";
import { Button } from "@/components/ui/button";
import { formatSql, minifySql, sqlExample } from "./logic";

export function Tool() {
  const [source, setSource] = useState(sqlExample);
  const [indent, setIndent] = useState(2);
  const [uppercase, setUppercase] = useState(true);
  const [minified, setMinified] = useState(false);

  const output = useMemo(
    () =>
      minified
        ? minifySql(source)
        : formatSql(source, { indent, uppercaseKeywords: uppercase }),
    [source, indent, uppercase, minified],
  );

  return (
    <div className="flex flex-col gap-6">
      <Actions>
        <NumberField
          label="Indent"
          value={indent}
          onChange={setIndent}
          min={1}
          max={8}
          className="w-24"
        />
        <div className="flex flex-col gap-2 pb-2">
          <Toggle
            label="Uppercase keywords"
            checked={uppercase}
            onChange={setUppercase}
          />
          <Toggle label="Minify" checked={minified} onChange={setMinified} />
        </div>
        <div className="ml-auto flex gap-2 pb-1">
          <Button variant="secondary" size="sm" onClick={() => setSource(sqlExample)}>
            Example
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setSource("")}>
            Clear
          </Button>
        </div>
      </Actions>

      <SplitPane>
        <Panel title="Input">
          <CodeArea
            label="SQL input"
            value={source}
            onChange={setSource}
            rows={16}
            placeholder="SELECT * FROM …"
          />
        </Panel>

        <Panel
          title="Formatted"
          actions={
            <>
              <CopyButton value={output} />
              <DownloadButton value={output} filename="query.sql" mimeType="text/plain" />
            </>
          }
        >
          <CodeArea label="Formatted SQL" value={output} rows={16} readOnly />
        </Panel>
      </SplitPane>

      <Note>
        Hand-written rather than the usual dependency, which is 3 MB unpacked because it
        carries a grammar per dialect. The tokeniser is the part that matters: string
        literals, dollar-quoted function bodies, nested block comments and quoted
        identifiers are each captured whole and re-emitted byte-for-byte, so nothing
        inside them is reformatted. Try putting{" "}
        <code className="font-mono text-xs">&apos;-- not a comment&apos;</code> in a
        string.
      </Note>
    </div>
  );
}
