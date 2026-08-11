"use client";

import { profileResourceKeys } from "./resources";
import { TabbedScreen } from "./tabbed-screen";

/**
 * The nine profile sub-resources under one route.
 *
 * The keys come from the registry rather than being listed again here, so adding
 * a tenth is one edit rather than two that can disagree.
 */
export function ProfileScreen() {
  return (
    <TabbedScreen
      resourceKeys={profileResourceKeys}
      heading="Profile"
      description="Everything the about, résumé and landing pages render. Sections with no entries are hidden on the site rather than shown empty."
    />
  );
}
