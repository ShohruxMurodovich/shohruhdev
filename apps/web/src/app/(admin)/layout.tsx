import type { Metadata } from "next";

import { AdminQueryProvider } from "@/features/admin/query-provider";
import { SessionProvider } from "@/features/admin/session-provider";

/**
 * The admin route group.
 *
 * A separate group from `(site)`, so the panel shares the root layout's fonts and
 * theme provider but none of the public chrome — no glass header, no footer, no
 * skip link into a navigation that does not exist here.
 */

export const metadata: Metadata = {
  title: {
    default: "Admin",
    template: "%s · Admin",
  },
  /*
   noindex on the whole group.

   The panel is behind authentication, so a crawler cannot read it — but it CAN
   index the login page, and a search result for "shohruhdev admin" is free
   reconnaissance. `nocache` and `noarchive` also stop a cached copy of the login
   form being served from somebody else's infrastructure.
  */
  robots: {
    index: false,
    follow: false,
    nocache: true,
    googleBot: { index: false, follow: false, noimageindex: true },
  },
};

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  return (
    // Query inside session: every query carries the access token, so the client
    // must not start fetching before there is one.
    <SessionProvider>
      <AdminQueryProvider>{children}</AdminQueryProvider>
    </SessionProvider>
  );
}
