"use client";

import { useEffect, useState } from "react";
import { AlertTriangle, Check, X } from "lucide-react";
import {
  CodeArea,
  CopyButton,
  ErrorNote,
  Field,
  Note,
  Panel,
  Row,
  Select,
} from "@/features/playground/shell";
import {
  algorithms,
  digestsMatch,
  hashFile,
  hashText,
  isAvailable,
  toBase64,
  type Algorithm,
} from "./logic";

export function Tool() {
  const [algorithm, setAlgorithm] = useState<Algorithm>("SHA-256");
  const [input, setInput] = useState("Nothing you type here leaves your browser.");
  const [digest, setDigest] = useState("");
  const [fileName, setFileName] = useState<string>();
  const [error, setError] = useState<string>();
  const [compareTo, setCompareTo] = useState("");

  const available = isAvailable();

  /**
   * Hashing is async — SubtleCrypto returns a promise — so it cannot be derived
   * during render and has to live in state.
   *
   * `cancelled` guards the write: typing quickly starts several digests, and
   * without it a slow one can resolve after a later one and overwrite the newer
   * result with an older hash. The classic async-in-effect race.
   */
  useEffect(() => {
    if (!available || fileName) return;

    let cancelled = false;
    hashText(input, algorithm)
      .then((result) => {
        if (!cancelled) {
          setDigest(result);
          setError(undefined);
        }
      })
      .catch((cause) => {
        if (!cancelled) setError(cause instanceof Error ? cause.message : String(cause));
      });

    return () => {
      cancelled = true;
    };
  }, [input, algorithm, available, fileName]);

  const onFile = async (file: File | undefined) => {
    if (!file) return;
    setFileName(file.name);
    try {
      setDigest(await hashFile(file, algorithm));
      setError(undefined);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    }
  };

  const algorithmInfo = algorithms.find((a) => a.id === algorithm);
  const comparison =
    compareTo.trim() === "" ? undefined : digestsMatch(digest, compareTo);

  if (!available) {
    return (
      <ErrorNote>
        Web Crypto is unavailable. <code>crypto.subtle</code> requires a secure context —
        this page must be served over HTTPS or from localhost.
      </ErrorNote>
    );
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-end gap-3">
        <Select
          label="Algorithm"
          value={algorithm}
          onChange={setAlgorithm}
          options={algorithms.map((a) => ({ value: a.id, label: a.label }))}
          className="w-48"
        />
        <div className="flex flex-col gap-1.5">
          <label
            htmlFor="hash-file"
            className="text-xs font-medium text-muted-foreground"
          >
            Or hash a file
          </label>
          <input
            id="hash-file"
            type="file"
            onChange={(event) => onFile(event.target.files?.[0])}
            className="h-10 rounded-lg border border-border-control bg-surface px-3 py-1.5 text-sm text-muted-foreground file:mr-3 file:rounded file:border-0 file:bg-brand file:px-3 file:py-1 file:text-xs file:font-medium file:text-brand-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring"
          />
        </div>
      </div>

      {algorithmInfo?.note && (
        <p
          className={
            algorithm === "SHA-1"
              ? "flex items-start gap-2 rounded-lg border border-warning-text/40 bg-warning-text/5 px-3 py-2 text-sm text-foreground"
              : "rounded-lg border border-border bg-surface px-3 py-2 text-sm text-muted-foreground"
          }
        >
          {algorithm === "SHA-1" && (
            <AlertTriangle
              className="mt-0.5 size-4 shrink-0 text-warning-text"
              aria-hidden
            />
          )}
          <span>{algorithmInfo.note}</span>
        </p>
      )}

      {fileName ? (
        <Panel title="File">
          <p className="flex items-center justify-between gap-3 rounded-lg border border-border bg-surface px-3 py-2 text-sm">
            <span className="min-w-0 truncate font-mono text-foreground">{fileName}</span>
            <button
              type="button"
              onClick={() => {
                setFileName(undefined);
                setDigest("");
              }}
              className="shrink-0 rounded text-xs text-muted-foreground underline outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              back to text
            </button>
          </p>
        </Panel>
      ) : (
        <Panel title="Input">
          <CodeArea label="Text to hash" value={input} onChange={setInput} rows={6} />
        </Panel>
      )}

      {error && <ErrorNote>{error}</ErrorNote>}

      {digest && (
        <>
          <Panel title="Digest" actions={<CopyButton value={digest} />}>
            <dl className="rounded-lg border border-border bg-surface px-4 py-2">
              <Row label="Hex" value={digest} />
              <Row label="Base64" value={toBase64(digest)} />
              <Row
                label="Length"
                value={`${digest.length} hex characters · ${(digest.length / 2) * 8} bits`}
              />
            </dl>
          </Panel>

          <Panel title="Compare">
            <Field
              label="Expected digest"
              hint="paste one to check it matches"
              value={compareTo}
              onChange={setCompareTo}
              placeholder="e3b0c44298fc1c149afbf4c8996fb924…"
            />
            {comparison !== undefined && (
              <p
                className={
                  comparison
                    ? "flex items-center gap-2 rounded-lg border border-success-text/40 bg-success-text/5 px-3 py-2 text-sm text-foreground"
                    : "flex items-center gap-2 rounded-lg border border-danger-text/40 bg-danger-text/5 px-3 py-2 text-sm text-foreground"
                }
              >
                {comparison ? (
                  <Check className="size-4 shrink-0 text-success-text" aria-hidden />
                ) : (
                  <X className="size-4 shrink-0 text-danger-text" aria-hidden />
                )}
                {comparison ? "The digests match." : "The digests do not match."}
              </p>
            )}
          </Panel>
        </>
      )}

      <Note>
        <strong className="text-foreground">There is no MD5 here, deliberately.</strong>{" "}
        Web Crypto does not implement it, because MD5 has had practical collisions since
        2004 and chosen-prefix collisions since 2019. Offering it would mean shipping a
        hand-rolled implementation past a platform that refuses to provide one, so that
        someone can use it for the checksum they should not be using it for. SHA-1 is here
        — with the warning above — because git and older systems still emit it and reading
        an existing digest is a real need.
      </Note>
    </div>
  );
}
