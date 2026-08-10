"use client";

import { useEffect } from "react";
import Link from "next/link";
import { RefreshCw } from "lucide-react";
import { Container, Section } from "@/components/ui";
import { Button, buttonClass } from "@/components/ui/button";

/**
 * The error boundary for the public site.
 *
 * Must be a Client Component — React error boundaries rely on lifecycle behaviour that
 * only exists on the client. Scoped to the (site) group so a failure in one page does
 * not take the whole app to the root boundary and lose the header.
 *
 * The visitor is shown a generic message. `error.message` is deliberately NOT rendered:
 * a failed API call can carry an internal hostname or a database constraint name, and
 * an error page is the last place that should be published. The digest is shown instead
 * — Next generates it as a stable hash of the error, and it appears in the server logs
 * alongside the real stack trace.
 */
export default function SiteError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  useEffect(() => {
    // Logged from the client so a production error that only reproduces in a browser is
    // still visible somewhere. The server-side copy, with the full stack, is already in
    // the logs by the time this runs.
    console.error("Route error:", error.digest ?? error.message);
  }, [error]);

  return (
    <Section spacing="loose">
      <Container size="narrow">
        <div className="flex flex-col items-center gap-6 text-center">
          <p className="font-mono text-sm text-danger">Something broke</p>
          <h1 className="text-3xl font-semibold tracking-tight text-foreground">
            This page failed to load
          </h1>
          <p className="max-w-md text-pretty leading-relaxed text-muted-foreground">
            The error has been logged. Trying again often works — the cause is usually a
            request that timed out rather than anything permanent.
          </p>

          <div className="flex flex-wrap items-center justify-center gap-3 pt-2">
            {/*
              reset() re-renders the boundary's subtree without a full page load, which
              retries the failed data fetch. That is the right first action for a
              transient failure.
            */}
            <Button variant="primary" onClick={reset}>
              <RefreshCw aria-hidden />
              Try again
            </Button>
            <Link href="/" className={buttonClass({ variant: "secondary" })}>
              Go home
            </Link>
          </div>

          {error.digest && (
            <p className="pt-2 font-mono text-xs text-subtle-foreground">
              Reference: {error.digest}
            </p>
          )}
        </div>
      </Container>
    </Section>
  );
}
