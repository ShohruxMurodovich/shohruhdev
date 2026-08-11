import type { Metadata } from "next";

import { ResourceScreen } from "@/features/admin/resource-screen";

export const metadata: Metadata = { title: "Accounts" };

/**
 * A thin route file over the shared resource screen.
 *
 * The key is a STRING because a resource config holds zod schemas, icon
 * components and predicate functions — none of which cross the RSC boundary. The
 * client registry resolves it.
 */
export default function UsersPage() {
  return <ResourceScreen resourceKey="users" />;
}
