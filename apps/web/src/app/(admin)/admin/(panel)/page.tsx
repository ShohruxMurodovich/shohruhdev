import type { Metadata } from "next";

import { Dashboard } from "@/features/admin/dashboard";

export const metadata: Metadata = {
  title: "Dashboard",
};

/**
 * The admin landing page.
 *
 * A thin route file over a client component, which is the shape every admin page
 * takes. The panel is authenticated with a token held in browser memory, so
 * nothing here can be rendered on the server — a Server Component would have no
 * credential to fetch with.
 */
export default function AdminDashboardPage() {
  return <Dashboard />;
}
