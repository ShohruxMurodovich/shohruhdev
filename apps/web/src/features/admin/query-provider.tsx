"use client";

import * as React from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";

/**
 * The admin's query client.
 *
 * Every admin read is a browser fetch with a Bearer token, so none of it can be a
 * Server Component and all of it is a `useEffect` + `useState` + `cancelled` flag
 * by default. React 19's `react-hooks/set-state-in-effect` rule flags exactly
 * that shape, and it is right to: the pattern has four failure modes — a stale
 * response overwriting a fresh one, a setState after unmount, a refetch loop from
 * an unstable dependency, and no deduplication.
 *
 * The last one was real here. The sidebar badge and the dashboard both read
 * `/admin/dashboard`, so every visit to the panel made that query twice.
 */
export function AdminQueryProvider({ children }: { children: React.ReactNode }) {
  /*
   Created once, in state.

   A client constructed during render is a NEW client on every render, which
   throws away the cache each time and makes the whole thing an expensive
   useEffect. The lazy initialiser is what makes it per-mount.
  */
  const [client] = React.useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            /*
             Fresh for ten seconds.

             The admin is an editing surface: a save has to be visible
             immediately, so the cache is invalidated explicitly on every
             mutation. This window exists only to collapse the burst of reads a
             screen makes as it mounts — the badge and the dashboard, the picker
             and the field.
            */
            staleTime: 10_000,

            /*
             No retry on 4xx.

             The default retries three times, which for a 403 means three
             identical refusals and a screen that takes two seconds to say "not
             available to your role". A 401 is worse: adminFetch already refreshes
             and retries once, so a retry here would multiply that.
            */
            retry: (failureCount, error) => {
              const status = (error as { status?: number }).status ?? 0;
              if (status >= 400 && status < 500) return false;
              return failureCount < 2;
            },

            // Refetching on focus is right for a dashboard and wrong for a form
            // the editor has been typing into for ten minutes. Off by default;
            // the dashboard opts in.
            refetchOnWindowFocus: false,
          },
        },
      }),
  );

  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}
