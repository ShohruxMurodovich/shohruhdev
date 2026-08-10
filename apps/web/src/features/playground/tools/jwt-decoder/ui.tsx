"use client";

import { useMemo, useState } from "react";
import { AlertTriangle, Lock } from "lucide-react";
import {
  CodeArea,
  CopyButton,
  ErrorNote,
  Note,
  Panel,
  Row,
  SplitPane,
} from "@/features/playground/shell";
import { Button } from "@/components/ui/button";
import { decodeJwt } from "./logic";

/**
 * A demonstration token.
 *
 * The header and payload are real base64url and decode correctly; the signature
 * segment is filler, because this tool never verifies one and a valid signature
 * would imply otherwise. `exp` is 2027-08-01, so the example shows a live token
 * rather than an expired one.
 *
 * Deliberately obvious as a fake: an example that looked like a production token
 * invites pasting a production token next to it.
 */
const sample = [
  "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCIsImtpZCI6ImRlbW8ta2V5In0",
  "eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IlNob2hydXggQWJkdWxsYWV2IiwiaWF0IjoxNzg1NTQyNDAwLCJleHAiOjE4MTcwNzg0MDAsImlzcyI6Imh0dHBzOi8vc2hvaHJ1aGRldi51eiIsInJvbGVzIjpbImFkbWluIiwiZWRpdG9yIl19",
  "3Vt4b2hFY2Rlbm9wUXJTdFV2V3h5ejAxMjM0NTY3ODk",
].join(".");

export function Tool() {
  const [token, setToken] = useState(sample);

  /**
   * `now` is captured once per decode rather than read inside the render.
   *
   * Reading the clock during render makes the component impure and, under React's
   * strict double-render, produces two different "expires in" values for one
   * paint. Recomputing when the token changes is also the only time it matters.
   */
  const result = useMemo(() => decodeJwt(token, new Date()), [token]);

  return (
    <div className="flex flex-col gap-6">
      {/*
        Stated before anything else, because it is the thing that distinguishes
        this from the tool most people reach for.
      */}
      <div className="flex items-start gap-3 rounded-lg border border-brand-border bg-brand-subtle px-4 py-3">
        <Lock className="mt-0.5 size-4 shrink-0 text-brand-fg" aria-hidden />
        <p className="text-sm leading-relaxed text-muted-foreground">
          <span className="font-medium text-foreground">
            This decodes; it does not verify.
          </span>{" "}
          There is no field for a signing key, on purpose — a page that asks for one
          teaches people to paste production secrets into a browser. A decoded token tells
          you what it claims, never whether the claim is trustworthy.
        </p>
      </div>

      <div className="flex justify-end gap-2">
        <Button variant="secondary" size="sm" onClick={() => setToken(sample)}>
          Example
        </Button>
        <Button variant="ghost" size="sm" onClick={() => setToken("")}>
          Clear
        </Button>
      </div>

      <Panel title="Token">
        <CodeArea
          label="JWT"
          value={token}
          onChange={setToken}
          rows={5}
          placeholder="eyJhbGciOi…"
          invalid={!result.ok && token.trim() !== ""}
        />
      </Panel>

      {!result.ok && token.trim() !== "" && <ErrorNote>{result.error}</ErrorNote>}

      {result.ok && (
        <>
          {result.value.warnings.map((warning) => (
            <p
              key={warning}
              className="flex items-start gap-2 rounded-lg border border-warning-text/40 bg-warning-text/5 px-3 py-2 text-sm text-foreground"
            >
              <AlertTriangle
                className="mt-0.5 size-4 shrink-0 text-warning-text"
                aria-hidden
              />
              <span>{warning}</span>
            </p>
          ))}

          {result.value.expiry && (
            <p
              className={
                result.value.expiry.expired
                  ? "rounded-lg border border-danger-text/40 bg-danger-text/5 px-3 py-2 text-sm text-foreground"
                  : "rounded-lg border border-success-text/40 bg-success-text/5 px-3 py-2 text-sm text-foreground"
              }
            >
              {result.value.expiry.expired ? "Expired " : "Expires "}
              <span className="font-mono">{result.value.expiry.relative}</span>
              <span className="text-muted-foreground">
                {" "}
                — {result.value.expiry.at.toISOString().replace(".000", "")}
              </span>
            </p>
          )}

          {result.value.notYetValid && (
            <p className="rounded-lg border border-warning-text/40 bg-warning-text/5 px-3 py-2 text-sm text-foreground">
              Not valid until{" "}
              <span className="font-mono">{result.value.notYetValid.relative}</span> — the{" "}
              <code className="font-mono text-xs">nbf</code> claim is in the future.
            </p>
          )}

          <SplitPane>
            <Panel
              title="Header"
              actions={
                <CopyButton value={JSON.stringify(result.value.header, null, 2)} />
              }
            >
              <CodeArea
                label="Decoded header"
                value={JSON.stringify(result.value.header, null, 2)}
                rows={6}
                readOnly
              />
            </Panel>

            <Panel
              title="Payload"
              actions={
                <CopyButton value={JSON.stringify(result.value.payload, null, 2)} />
              }
            >
              <CodeArea
                label="Decoded payload"
                value={JSON.stringify(result.value.payload, null, 2)}
                rows={6}
                readOnly
              />
            </Panel>
          </SplitPane>

          <Panel title="Claims">
            <dl className="rounded-lg border border-border bg-surface px-4 py-2">
              {result.value.claims.map((claim) => (
                <Row
                  key={claim.key}
                  label={claim.label ? `${claim.label} (${claim.key})` : claim.key}
                  value={
                    <>
                      {typeof claim.value === "object"
                        ? JSON.stringify(claim.value)
                        : String(claim.value)}
                      {claim.rendered && (
                        <span className="ml-2 text-subtle-foreground">
                          {claim.rendered}
                        </span>
                      )}
                    </>
                  }
                />
              ))}
            </dl>
          </Panel>

          <Panel title="Signature">
            <p className="break-all rounded-lg border border-border bg-inset px-3 py-2 font-mono text-xs text-muted-foreground">
              {result.value.signature || "(empty)"}
            </p>
            <Note>
              Shown as the raw base64url it is. These are bytes, not text, and there is
              nothing useful to decode them into — the only thing you can do with a
              signature is verify it against the key that produced it, on the server that
              holds that key.
            </Note>
          </Panel>
        </>
      )}
    </div>
  );
}
