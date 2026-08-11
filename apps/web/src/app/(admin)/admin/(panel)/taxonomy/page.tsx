import type { Metadata } from "next";

import { TabbedScreen } from "@/features/admin/tabbed-screen";

export const metadata: Metadata = { title: "Categories & tags" };

export default function TaxonomyPage() {
  return (
    <TabbedScreen
      resourceKeys={["categories", "tags"]}
      heading="Categories & tags"
      description="One category table serves both projects and posts, scoped by kind. Tags are blog-only."
    />
  );
}
