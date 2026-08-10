import type { LucideIcon } from "lucide-react";
import {
  FileText,
  FolderKanban,
  Image,
  LayoutDashboard,
  MessageSquare,
  Settings,
  Tags,
  UserRound,
  Users,
} from "lucide-react";

/**
 * The admin navigation.
 *
 * A plain data structure, in a non-"use client" module, so both the sidebar and
 * any future breadcrumb read from one source. Icons are component references
 * rather than names: a name would need a lookup table that the bundler cannot
 * tree-shake, so every icon in the library would ship whether or not it is used.
 */

export type NavItem = {
  href: string;
  label: string;
  icon: LucideIcon;
  /**
   * The permission that reveals this item, or a role.
   *
   * Whichever the API actually checks on the corresponding routes — stated here
   * so the two cannot drift into a menu that offers something the server refuses.
   * Undefined means everybody with a session sees it.
   */
  permission?: string;
  role?: string;
  /** A live count, resolved by the sidebar. */
  badge?: "pendingComments" | "unreadMessages";
};

export type NavSection = {
  label: string;
  items: NavItem[];
};

export const navSections: NavSection[] = [
  {
    label: "Overview",
    items: [
      {
        href: "/admin",
        label: "Dashboard",
        icon: LayoutDashboard,
        permission: "analytics:read",
      },
    ],
  },
  {
    label: "Content",
    items: [
      {
        href: "/admin/projects",
        label: "Projects",
        icon: FolderKanban,
        permission: "projects:read",
      },
      { href: "/admin/posts", label: "Blog", icon: FileText, permission: "blog:read" },
      {
        href: "/admin/comments",
        label: "Comments",
        icon: MessageSquare,
        permission: "comments:read",
        badge: "pendingComments",
      },
      {
        href: "/admin/taxonomy",
        label: "Categories & tags",
        icon: Tags,
        permission: "blog:read",
      },
      { href: "/admin/media", label: "Media", icon: Image, permission: "media:read" },
    ],
  },
  {
    label: "Site",
    items: [
      {
        href: "/admin/profile",
        label: "Profile",
        icon: UserRound,
        permission: "profile:read",
      },
      {
        href: "/admin/messages",
        label: "Inbox",
        icon: MessageSquare,
        permission: "messages:read",
        badge: "unreadMessages",
      },
    ],
  },
  {
    label: "System",
    items: [
      // Both are gated by ROLE rather than permission, matching the router: the
      // seeded editor role holds no permission that reaches either, so a role
      // check states the intent directly instead of relying on the absence of a
      // grant nobody has.
      { href: "/admin/users", label: "Accounts", icon: Users, role: "admin" },
      { href: "/admin/settings", label: "Settings", icon: Settings, role: "admin" },
    ],
  },
];

/**
 * Whether a nav link is the current page.
 *
 * `/admin` is matched exactly. Prefix-matching it would light up the Dashboard
 * item on every page in the panel, because every admin path starts with `/admin`.
 */
export function isActive(pathname: string, href: string): boolean {
  if (href === "/admin") return pathname === "/admin";
  return pathname === href || pathname.startsWith(`${href}/`);
}
