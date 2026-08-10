import { AdminShell } from "@/features/admin/shell";

/**
 * Wraps every admin page except the login screen.
 *
 * The `(panel)` route group is what excludes it. A layout at `admin/` would
 * apply to everything under /admin INCLUDING /admin/login, and a login form
 * rendered inside a sidebar listing pages the visitor cannot reach is both a
 * confusing screen and a small information leak.
 *
 * Route groups do not appear in the URL, so `(panel)/page.tsx` is still `/admin`.
 */
export default function AdminAreaLayout({ children }: { children: React.ReactNode }) {
  return <AdminShell>{children}</AdminShell>;
}
