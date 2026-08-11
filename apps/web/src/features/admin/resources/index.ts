import { z } from "zod";
import {
  Award,
  Building2,
  FileText,
  FolderKanban,
  GraduationCap,
  Image,
  Languages,
  Link2,
  Mail,
  MessageSquare,
  Milestone,
  Quote,
  Settings,
  Sparkles,
  Tags,
  Users,
  Wrench,
} from "lucide-react";
import { ArchiveRestore, Check, Eye, Send, ShieldAlert, Trash } from "lucide-react";

import { defineResource, type Resource } from "./define";

/**
 * The resource registry.
 *
 * A client module: every config here holds zod schemas and icon components,
 * neither of which survives the RSC boundary. Route files pass a string key and
 * `getResource` resolves it on the client — which is the whole reason the
 * registry exists rather than the config being a prop.
 */

// ---------------------------------------------------------------------------
// shared pieces
// ---------------------------------------------------------------------------

/**
 * A URL field that accepts an empty string.
 *
 * `z.url()` rejects "", so an optional URL left blank fails validation before the
 * request is even attempted. Every optional URL on the site is blank most of the
 * time — several of these systems are internal and have no public address at all
 * — so this shape is the common case, not the exception.
 */
const optionalUrl = z
  .string()
  .trim()
  .refine((value) => value === "" || /^https?:\/\/\S+$/.test(value), {
    message: "Must be an absolute http:// or https:// URL",
  });

const optionalDate = z.string().trim();
const requiredDate = z.string().trim().min(1, "Required");

const projectStatuses = [
  { value: "draft", label: "Draft" },
  { value: "published", label: "Published" },
  { value: "archived", label: "Archived" },
];

const postStatuses = [
  { value: "draft", label: "Draft" },
  { value: "scheduled", label: "Scheduled" },
  { value: "published", label: "Published" },
  { value: "archived", label: "Archived" },
];

// ---------------------------------------------------------------------------
// content
// ---------------------------------------------------------------------------

const projects = defineResource({
  key: "projects",
  singular: "Project",
  plural: "Projects",
  icon: FolderKanban,
  description: "Case studies: the problem, what you built, and what it achieved.",
  endpoint: "/admin/projects",
  readPermission: "projects:read",
  writePermission: "projects:write",
  reorderable: true,
  softDeleted: true,

  columns: [
    { key: "title", label: "Title" },
    { key: "status", label: "Status", render: "badge" },
    { key: "category", label: "Category", hideBelow: "md" },
    { key: "featured", label: "Featured", render: "boolean", hideBelow: "lg" },
    { key: "view_count", label: "Views", render: "number", numeric: true, hideBelow: "lg" },
    { key: "updated_at", label: "Updated", render: "relative", hideBelow: "sm" },
  ],

  filters: [
    { kind: "search", name: "q", label: "Search", placeholder: "Title, slug or company" },
    { kind: "select", name: "status", label: "Status", options: projectStatuses },
    { kind: "toggle", name: "include_deleted", label: "Show deleted" },
  ],

  fields: [
    { kind: "text", name: "title", label: "Title", required: true, maxLength: 200 },
    {
      kind: "slug",
      name: "slug",
      label: "Slug",
      from: "title",
      help: "Leave blank to derive it from the title. It becomes the URL.",
    },
    {
      kind: "textarea",
      name: "summary",
      label: "Summary",
      required: true,
      rows: 2,
      maxLength: 500,
      help: "The card line. It has to survive a two-line clamp on mobile.",
    },
    { kind: "select", name: "status", label: "Status", options: projectStatuses, required: true },
    { kind: "boolean", name: "featured", label: "Feature on the landing page" },
    { kind: "reference", name: "category_id", label: "Category", endpoint: "/admin/categories?kind=project" },
    { kind: "media", name: "cover_image_id", label: "Cover image", accept: "image" },

    { kind: "markdown", name: "problem", label: "The problem" },
    { kind: "markdown", name: "solution", label: "The solution" },
    { kind: "markdown", name: "challenges", label: "Challenges" },
    { kind: "textarea", name: "architecture", label: "Architecture", rows: 4 },

    { kind: "text", name: "role", label: "Your role", help: 'e.g. "Sole architect", "Team Lead"' },
    { kind: "text", name: "company", label: "Company" },
    { kind: "stringList", name: "tech_stack", label: "Tech stack", placeholder: "PostgreSQL" },
    {
      kind: "metrics",
      name: "metrics",
      label: "Outcome metrics",
      help: "The most credible thing on a card. Numbers, not adjectives.",
    },

    { kind: "url", name: "repo_url", label: "Repository" },
    { kind: "url", name: "live_url", label: "Live URL" },
    { kind: "url", name: "case_study_url", label: "Case study" },

    { kind: "date", name: "started_at", label: "Started" },
    { kind: "date", name: "ended_at", label: "Ended", help: "Leave blank if ongoing." },

    { kind: "text", name: "meta_title", label: "SEO title", help: "Blank derives from the title." },
    { kind: "textarea", name: "meta_description", label: "SEO description", rows: 2 },
  ],

  schema: z.object({
    title: z.string().trim().min(1, "Required").max(200),
    slug: z.string().trim(),
    summary: z.string().trim().min(1, "Required").max(500),
    status: z.enum(["draft", "published", "archived"]),
    repo_url: optionalUrl,
    live_url: optionalUrl,
    case_study_url: optionalUrl,
    started_at: optionalDate,
    ended_at: optionalDate,
  }),

  defaults: {
    status: "draft",
    featured: false,
    tech_stack: [],
    metrics: [],
    title: "",
    slug: "",
    summary: "",
    problem: "",
    solution: "",
    challenges: "",
    architecture: "",
    role: "",
    company: "",
    repo_url: "",
    live_url: "",
    case_study_url: "",
    started_at: "",
    ended_at: "",
    meta_title: "",
    meta_description: "",
    category_id: "",
    cover_image_id: "",
  },

  actions: [
    {
      id: "restore",
      label: "Restore",
      icon: ArchiveRestore,
      path: "/restore",
      method: "POST",
      when: (row) => Boolean(row.deleted_at),
    },
    {
      id: "purge",
      label: "Delete permanently",
      icon: Trash,
      path: "/purge",
      method: "DELETE",
      destructive: true,
      when: (row) => Boolean(row.deleted_at),
      confirm: {
        title: "Delete this project permanently?",
        body: "The row is removed and its slug freed. This cannot be undone.",
        confirmLabel: "Delete permanently",
      },
    },
  ],
});

const posts = defineResource({
  key: "posts",
  singular: "Post",
  plural: "Blog",
  icon: FileText,
  description:
    "Posts written here are Markdown. Posts written in the repository are MDX and are edited there.",
  endpoint: "/admin/posts",
  readPermission: "blog:read",
  writePermission: "blog:write",
  softDeleted: true,

  columns: [
    { key: "title", label: "Title" },
    { key: "status", label: "Status", render: "badge" },
    { key: "source", label: "Source", render: "badge", hideBelow: "md" },
    { key: "tags", label: "Tags", render: "tags", hideBelow: "lg" },
    { key: "view_count", label: "Views", render: "number", numeric: true, hideBelow: "lg" },
    { key: "published_at", label: "Published", render: "date", hideBelow: "sm" },
  ],

  filters: [
    { kind: "search", name: "q", label: "Search", placeholder: "Title or slug" },
    { kind: "select", name: "status", label: "Status", options: postStatuses },
    { kind: "toggle", name: "include_deleted", label: "Show deleted" },
  ],

  fields: [
    { kind: "text", name: "title", label: "Title", required: true, maxLength: 200 },
    { kind: "slug", name: "slug", label: "Slug", from: "title", help: "Leave blank to derive it." },
    { kind: "textarea", name: "excerpt", label: "Excerpt", rows: 2 },
    { kind: "select", name: "status", label: "Status", options: postStatuses, required: true },
    {
      kind: "date",
      name: "published_at",
      label: "Publish date",
      help: "Required for a scheduled post, and it has to be in the future.",
    },
    { kind: "boolean", name: "featured", label: "Feature on the landing page" },
    { kind: "reference", name: "category_id", label: "Category", endpoint: "/admin/categories?kind=blog" },
    { kind: "stringList", name: "tags", label: "Tags", placeholder: "postgres" },
    { kind: "media", name: "cover_image_id", label: "Cover image", accept: "image" },
    {
      kind: "markdown",
      name: "body",
      label: "Body",
      required: true,
      help: "Markdown. The preview is rendered by the same pipeline the published page uses.",
    },
    { kind: "text", name: "meta_title", label: "SEO title" },
    { kind: "textarea", name: "meta_description", label: "SEO description", rows: 2 },
  ],

  schema: z.object({
    title: z.string().trim().min(1, "Required").max(200),
    slug: z.string().trim(),
    body: z.string().trim().min(1, "Required"),
    status: z.enum(["draft", "scheduled", "published", "archived"]),
    published_at: optionalDate,
  }),

  defaults: {
    status: "draft",
    featured: false,
    tags: [],
    title: "",
    slug: "",
    excerpt: "",
    body: "",
    published_at: "",
    category_id: "",
    cover_image_id: "",
    meta_title: "",
    meta_description: "",
  },

  actions: [
    {
      id: "publish",
      label: "Publish",
      icon: Send,
      path: "/status",
      method: "PATCH",
      body: { status: "published" },
      when: (row) => row.status === "draft" && row.source === "database",
    },
    {
      id: "unpublish",
      label: "Move to draft",
      icon: Eye,
      path: "/status",
      method: "PATCH",
      body: { status: "draft" },
      when: (row) => row.status === "published" && row.source === "database",
    },
    {
      id: "restore",
      label: "Restore",
      icon: ArchiveRestore,
      path: "/restore",
      method: "POST",
      when: (row) => Boolean(row.deleted_at),
    },
  ],
});

const comments = defineResource({
  key: "comments",
  singular: "Comment",
  plural: "Comments",
  icon: MessageSquare,
  description: "Nothing appears on the site until it is approved.",
  endpoint: "/admin/comments",
  readPermission: "comments:read",
  writePermission: "comments:moderate",

  columns: [
    { key: "author_name", label: "Author" },
    { key: "body", label: "Comment" },
    { key: "status", label: "Status", render: "badge" },
    { key: "author_email", label: "Email", render: "email", hideBelow: "lg" },
    { key: "created_at", label: "Received", render: "relative", hideBelow: "sm" },
  ],

  filters: [
    {
      kind: "select",
      name: "status",
      label: "Status",
      options: [
        { value: "pending", label: "Pending" },
        { value: "approved", label: "Approved" },
        { value: "rejected", label: "Rejected" },
        { value: "spam", label: "Spam" },
      ],
    },
  ],

  // Comments are moderated, never authored, so there is no form. `fields` is
  // empty and the table offers no create button — which falls out of the config
  // rather than needing a flag.
  fields: [],
  schema: z.object({}),

  actions: [
    {
      id: "approve",
      label: "Approve",
      icon: Check,
      method: "PATCH",
      body: { status: "approved" },
      permission: "comments:moderate",
      when: (row) => row.status !== "approved",
    },
    {
      id: "reject",
      label: "Reject",
      icon: ShieldAlert,
      method: "PATCH",
      body: { status: "rejected" },
      permission: "comments:moderate",
      when: (row) => row.status !== "rejected",
    },
    {
      id: "spam",
      label: "Mark as spam",
      icon: Trash,
      method: "PATCH",
      body: { status: "spam" },
      permission: "comments:moderate",
      destructive: true,
      when: (row) => row.status !== "spam",
    },
  ],
});

const categories = defineResource({
  key: "categories",
  singular: "Category",
  plural: "Categories",
  icon: Tags,
  description: "Shared by projects and posts, scoped by kind.",
  endpoint: "/admin/categories",
  readPermission: "projects:read",
  writePermission: "projects:write",
  unpaginated: true,

  columns: [
    { key: "name", label: "Name" },
    { key: "kind", label: "Kind", render: "badge" },
    { key: "slug", label: "Slug", hideBelow: "md" },
    { key: "item_count", label: "Items", render: "number", numeric: true },
    { key: "sort_order", label: "Order", render: "number", numeric: true, hideBelow: "lg" },
  ],

  filters: [
    {
      kind: "select",
      name: "kind",
      label: "Kind",
      options: [
        { value: "project", label: "Project" },
        { value: "blog", label: "Blog" },
      ],
    },
  ],

  fields: [
    { kind: "text", name: "name", label: "Name", required: true },
    { kind: "slug", name: "slug", label: "Slug", from: "name" },
    {
      kind: "select",
      name: "kind",
      label: "Kind",
      required: true,
      options: [
        { value: "project", label: "Project" },
        { value: "blog", label: "Blog" },
      ],
      help: "Cannot be changed later — everything filed here would stop appearing.",
    },
    { kind: "textarea", name: "description", label: "Description", rows: 2 },
    { kind: "text", name: "icon", label: "Icon", help: "A lucide icon name." },
    { kind: "number", name: "sort_order", label: "Sort order", min: 0 },
  ],

  schema: z.object({
    name: z.string().trim().min(1, "Required"),
    slug: z.string().trim(),
    kind: z.enum(["project", "blog"]),
  }),

  defaults: { name: "", slug: "", kind: "project", description: "", icon: "", sort_order: 0 },
});

const tags = defineResource({
  key: "tags",
  singular: "Tag",
  plural: "Tags",
  icon: Tags,
  endpoint: "/admin/tags",
  readPermission: "blog:read",
  writePermission: "blog:write",
  unpaginated: true,

  columns: [
    { key: "name", label: "Name" },
    { key: "slug", label: "Slug", hideBelow: "sm" },
    { key: "post_count", label: "Posts", render: "number", numeric: true },
  ],

  fields: [
    { kind: "text", name: "name", label: "Name", required: true },
    { kind: "slug", name: "slug", label: "Slug", from: "name" },
    { kind: "text", name: "color", label: "Colour", help: "A hex colour like #4EA4DD." },
  ],

  schema: z.object({
    name: z.string().trim().min(1, "Required"),
    slug: z.string().trim(),
    color: z
      .string()
      .trim()
      .refine((v) => v === "" || /^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/.test(v), {
        message: "Must be a hex colour like #4EA4DD",
      }),
  }),

  defaults: { name: "", slug: "", color: "" },
});

const media = defineResource({
  key: "media",
  singular: "Asset",
  plural: "Media",
  icon: Image,
  description: "Uploads go straight to storage and are verified against their declared type.",
  endpoint: "/admin/media",
  readPermission: "media:read",
  writePermission: "media:write",

  columns: [
    { key: "url", label: "", render: "thumbnail" },
    { key: "original_name", label: "Name" },
    { key: "kind", label: "Kind", render: "badge", hideBelow: "md" },
    { key: "size_bytes", label: "Size", numeric: true, hideBelow: "sm" },
    { key: "verified", label: "Verified", render: "boolean", hideBelow: "lg" },
    { key: "created_at", label: "Uploaded", render: "relative", hideBelow: "lg" },
  ],

  filters: [
    { kind: "search", name: "q", label: "Search", placeholder: "Name, alt or caption" },
    {
      kind: "select",
      name: "kind",
      label: "Kind",
      options: [
        { value: "image", label: "Image" },
        { value: "document", label: "Document" },
      ],
    },
  ],

  // Only alt and caption are editable; the key, size and checksum describe an
  // object in storage and the API refuses to change them.
  fields: [
    {
      kind: "text",
      name: "alt",
      label: "Alt text",
      required: true,
      help: "What the image shows, for someone who cannot see it.",
    },
    { kind: "text", name: "caption", label: "Caption" },
  ],

  schema: z.object({
    alt: z.string().trim().min(1, "Required for images"),
    caption: z.string().trim(),
  }),

  defaults: { alt: "", caption: "" },
});

// ---------------------------------------------------------------------------
// profile
// ---------------------------------------------------------------------------

const skillGroups = defineResource({
  key: "skill-groups",
  singular: "Skill group",
  plural: "Skill groups",
  icon: Sparkles,
  endpoint: "/admin/profile/skill-groups",
  readPermission: "profile:read",
  writePermission: "profile:write",
  unpaginated: true,
  reorderable: true,

  columns: [
    { key: "name", label: "Name" },
    { key: "slug", label: "Slug", hideBelow: "sm" },
    { key: "sort_order", label: "Order", render: "number", numeric: true },
  ],

  fields: [
    { kind: "text", name: "name", label: "Name", required: true },
    { kind: "slug", name: "slug", label: "Slug", from: "name" },
    { kind: "text", name: "icon", label: "Icon" },
    { kind: "number", name: "sort_order", label: "Sort order", min: 0 },
  ],

  schema: z.object({ name: z.string().trim().min(1, "Required"), slug: z.string().trim() }),
  defaults: { name: "", slug: "", icon: "", sort_order: 0 },
});

const skills = defineResource({
  key: "skills",
  singular: "Skill",
  plural: "Skills",
  icon: Wrench,
  endpoint: "/admin/profile/skills",
  readPermission: "profile:read",
  writePermission: "profile:write",
  unpaginated: true,
  reorderable: true,

  columns: [
    { key: "name", label: "Name" },
    { key: "level", label: "Level", render: "number", numeric: true, hideBelow: "sm" },
    { key: "featured", label: "Featured", render: "boolean", hideBelow: "md" },
  ],

  fields: [
    { kind: "text", name: "name", label: "Name", required: true },
    {
      kind: "reference",
      name: "group_id",
      label: "Group",
      endpoint: "/admin/profile/skill-groups",
      required: true,
    },
    { kind: "text", name: "icon", label: "Icon", help: "A lucide or simple-icons slug." },
    {
      kind: "number",
      name: "level",
      label: "Level",
      min: 0,
      max: 5,
      help: "0 renders no meter, which is the honest option for a skill you would rather not self-rate.",
    },
    { kind: "number", name: "years_experience", label: "Years", min: 0, max: 60, step: 0.5 },
    { kind: "boolean", name: "featured", label: "Featured" },
    { kind: "number", name: "sort_order", label: "Sort order", min: 0 },
  ],

  schema: z.object({
    name: z.string().trim().min(1, "Required"),
    group_id: z.string().trim().min(1, "Required"),
    level: z.number().min(0).max(5),
  }),

  defaults: { name: "", group_id: "", icon: "", level: 0, years_experience: 0, featured: false, sort_order: 0 },
});

const experiences = defineResource({
  key: "experiences",
  singular: "Role",
  plural: "Experience",
  icon: Building2,
  endpoint: "/admin/profile/experiences",
  readPermission: "profile:read",
  writePermission: "profile:write",
  unpaginated: true,

  columns: [
    { key: "company", label: "Company" },
    { key: "title", label: "Title" },
    { key: "started_at", label: "From", render: "date", hideBelow: "sm" },
    { key: "ended_at", label: "To", render: "date", hideBelow: "md" },
  ],

  fields: [
    { kind: "text", name: "company", label: "Company", required: true },
    { kind: "text", name: "title", label: "Title", required: true },
    { kind: "text", name: "location", label: "Location" },
    {
      kind: "text",
      name: "employment_type",
      label: "Employment type",
      help: 'Free text — "Part-time, concurrent with REALSOFT" carries real information.',
    },
    { kind: "textarea", name: "summary", label: "Summary", rows: 3 },
    { kind: "stringList", name: "highlights", label: "Highlights", placeholder: "Cut manual data entry ~60%" },
    { kind: "stringList", name: "tech_stack", label: "Tech stack" },
    { kind: "url", name: "company_url", label: "Company URL" },
    { kind: "media", name: "company_logo_id", label: "Company logo", accept: "image" },
    { kind: "date", name: "started_at", label: "Started", required: true },
    { kind: "date", name: "ended_at", label: "Ended", help: "Leave blank for the current role." },
    { kind: "number", name: "sort_order", label: "Sort order", min: 0 },
  ],

  schema: z.object({
    company: z.string().trim().min(1, "Required"),
    title: z.string().trim().min(1, "Required"),
    started_at: requiredDate,
    ended_at: optionalDate,
    company_url: optionalUrl,
  }),

  defaults: {
    company: "", title: "", location: "", employment_type: "", summary: "",
    highlights: [], tech_stack: [], company_url: "", company_logo_id: "",
    started_at: "", ended_at: "", sort_order: 0,
  },
});

const education = defineResource({
  key: "education",
  singular: "Qualification",
  plural: "Education",
  icon: GraduationCap,
  endpoint: "/admin/profile/education",
  readPermission: "profile:read",
  writePermission: "profile:write",
  unpaginated: true,

  columns: [
    { key: "institution", label: "Institution" },
    { key: "degree", label: "Degree", hideBelow: "sm" },
    { key: "started_at", label: "From", render: "date", hideBelow: "md" },
    { key: "is_expected", label: "Expected", render: "boolean", hideBelow: "lg" },
  ],

  fields: [
    { kind: "text", name: "institution", label: "Institution", required: true },
    { kind: "text", name: "degree", label: "Degree" },
    { kind: "text", name: "field", label: "Field" },
    { kind: "text", name: "location", label: "Location" },
    { kind: "textarea", name: "description", label: "Description", rows: 2 },
    { kind: "text", name: "grade", label: "Grade" },
    { kind: "date", name: "started_at", label: "Started", required: true },
    { kind: "date", name: "ended_at", label: "Ended" },
    {
      kind: "boolean",
      name: "is_expected",
      label: "Expected rather than completed",
      help: 'Renders as "expected <year>", so the end date is required when this is on.',
    },
    { kind: "media", name: "logo_id", label: "Logo", accept: "image" },
    { kind: "number", name: "sort_order", label: "Sort order", min: 0 },
  ],

  schema: z.object({
    institution: z.string().trim().min(1, "Required"),
    started_at: requiredDate,
    ended_at: optionalDate,
  }),

  defaults: {
    institution: "", degree: "", field: "", location: "", description: "", grade: "",
    started_at: "", ended_at: "", is_expected: false, logo_id: "", sort_order: 0,
  },
});

const timeline = defineResource({
  key: "timeline",
  singular: "Entry",
  plural: "Timeline",
  icon: Milestone,
  endpoint: "/admin/profile/timeline",
  readPermission: "profile:read",
  writePermission: "profile:write",
  unpaginated: true,

  columns: [
    { key: "title", label: "Title" },
    { key: "kind", label: "Kind", render: "badge", hideBelow: "sm" },
    { key: "occurred_at", label: "When", render: "date", hideBelow: "md" },
    { key: "is_milestone", label: "Milestone", render: "boolean", hideBelow: "lg" },
  ],

  fields: [
    { kind: "text", name: "title", label: "Title", required: true },
    {
      kind: "select",
      name: "kind",
      label: "Kind",
      required: true,
      options: [
        { value: "work", label: "Work" },
        { value: "education", label: "Education" },
        { value: "achievement", label: "Achievement" },
        { value: "project", label: "Project" },
        { value: "certificate", label: "Certificate" },
      ],
    },
    { kind: "text", name: "subtitle", label: "Subtitle" },
    { kind: "textarea", name: "description", label: "Description", rows: 3 },
    { kind: "text", name: "icon", label: "Icon" },
    { kind: "url", name: "url", label: "Link" },
    { kind: "date", name: "occurred_at", label: "Occurred", required: true },
    { kind: "date", name: "ended_at", label: "Ended" },
    { kind: "boolean", name: "is_milestone", label: "Render with extra emphasis" },
    { kind: "number", name: "sort_order", label: "Sort order", min: 0 },
  ],

  schema: z.object({
    title: z.string().trim().min(1, "Required"),
    kind: z.enum(["work", "education", "achievement", "project", "certificate"]),
    occurred_at: requiredDate,
    ended_at: optionalDate,
    url: optionalUrl,
  }),

  defaults: {
    title: "", kind: "work", subtitle: "", description: "", icon: "", url: "",
    occurred_at: "", ended_at: "", is_milestone: false, sort_order: 0,
  },
});

const certificates = defineResource({
  key: "certificates",
  singular: "Certificate",
  plural: "Certificates",
  icon: Award,
  description: "A credential nobody can verify is decoration, so the link is prominent.",
  endpoint: "/admin/profile/certificates",
  readPermission: "profile:read",
  writePermission: "profile:write",
  unpaginated: true,

  columns: [
    { key: "name", label: "Name" },
    { key: "issuer", label: "Issuer", hideBelow: "sm" },
    { key: "issued_at", label: "Issued", render: "date", hideBelow: "md" },
    { key: "expires_at", label: "Expires", render: "date", hideBelow: "lg" },
  ],

  fields: [
    { kind: "text", name: "name", label: "Name", required: true },
    { kind: "text", name: "issuer", label: "Issuer", required: true },
    { kind: "textarea", name: "description", label: "Description", rows: 2 },
    { kind: "text", name: "credential_id", label: "Credential ID" },
    { kind: "url", name: "credential_url", label: "Verification URL" },
    { kind: "date", name: "issued_at", label: "Issued", required: true },
    { kind: "date", name: "expires_at", label: "Expires", help: "Blank means it does not expire." },
    { kind: "media", name: "image_id", label: "Image", accept: "image" },
    { kind: "number", name: "sort_order", label: "Sort order", min: 0 },
  ],

  schema: z.object({
    name: z.string().trim().min(1, "Required"),
    issuer: z.string().trim().min(1, "Required"),
    issued_at: requiredDate,
    expires_at: optionalDate,
    credential_url: optionalUrl,
  }),

  defaults: {
    name: "", issuer: "", description: "", credential_id: "", credential_url: "",
    issued_at: "", expires_at: "", image_id: "", sort_order: 0,
  },
});

const testimonials = defineResource({
  key: "testimonials",
  singular: "Testimonial",
  plural: "Testimonials",
  icon: Quote,
  description: "Nothing appears on the site until it is published.",
  endpoint: "/admin/profile/testimonials",
  readPermission: "profile:read",
  writePermission: "profile:write",
  unpaginated: true,

  columns: [
    { key: "author_name", label: "Author" },
    { key: "quote", label: "Quote" },
    { key: "is_published", label: "Published", render: "boolean" },
    { key: "featured", label: "Featured", render: "boolean", hideBelow: "lg" },
  ],

  fields: [
    { kind: "text", name: "author_name", label: "Author", required: true },
    { kind: "text", name: "author_title", label: "Their title" },
    { kind: "text", name: "author_company", label: "Their company" },
    { kind: "url", name: "author_url", label: "Their URL" },
    { kind: "media", name: "avatar_id", label: "Avatar", accept: "image" },
    { kind: "textarea", name: "quote", label: "Quote", required: true, rows: 4 },
    { kind: "number", name: "rating", label: "Rating", min: 0, max: 5, help: "0 renders no stars." },
    {
      kind: "reference",
      name: "related_project_id",
      label: "About which project",
      endpoint: "/admin/projects",
      labelKey: "title",
      help: "A quote tied to specific work is far more credible than a free-floating one.",
    },
    { kind: "date", name: "received_at", label: "Received" },
    { kind: "boolean", name: "is_published", label: "Publish on the site" },
    { kind: "boolean", name: "featured", label: "Featured" },
    { kind: "number", name: "sort_order", label: "Sort order", min: 0 },
  ],

  schema: z.object({
    author_name: z.string().trim().min(1, "Required"),
    quote: z.string().trim().min(1, "Required"),
    rating: z.number().min(0).max(5),
    author_url: optionalUrl,
    received_at: optionalDate,
  }),

  defaults: {
    author_name: "", author_title: "", author_company: "", author_url: "", avatar_id: "",
    quote: "", rating: 0, related_project_id: "", received_at: "",
    is_published: false, featured: false, sort_order: 0,
  },
});

const socialLinks = defineResource({
  key: "social-links",
  singular: "Link",
  plural: "Social links",
  icon: Link2,
  endpoint: "/admin/profile/social-links",
  readPermission: "profile:read",
  writePermission: "profile:write",
  unpaginated: true,

  columns: [
    { key: "platform", label: "Platform", render: "badge" },
    { key: "url", label: "URL" },
    { key: "is_primary", label: "In the hero row", render: "boolean", hideBelow: "md" },
  ],

  fields: [
    {
      kind: "select",
      name: "platform",
      label: "Platform",
      required: true,
      options: [
        { value: "github", label: "GitHub" },
        { value: "linkedin", label: "LinkedIn" },
        { value: "telegram", label: "Telegram" },
        { value: "email", label: "Email" },
        { value: "twitter", label: "Twitter" },
        { value: "website", label: "Website" },
        { value: "phone", label: "Phone" },
      ],
      help: "Keyed by platform — there is exactly one GitHub link.",
    },
    { kind: "text", name: "label", label: "Label" },
    {
      kind: "text",
      name: "url",
      label: "URL",
      required: true,
      help: "mailto: for email and tel: for phone; http(s) for everything else.",
    },
    { kind: "text", name: "handle", label: "Handle" },
    { kind: "text", name: "icon", label: "Icon" },
    { kind: "boolean", name: "is_primary", label: "Show in the hero button row" },
    { kind: "boolean", name: "is_visible", label: "Visible" },
    { kind: "number", name: "sort_order", label: "Sort order", min: 0 },
  ],

  schema: z.object({
    platform: z.enum(["github", "linkedin", "telegram", "email", "twitter", "website", "phone"]),
    url: z.string().trim().min(1, "Required"),
  }),

  defaults: {
    platform: "github", label: "", url: "", handle: "", icon: "",
    is_primary: false, is_visible: true, sort_order: 0,
  },
});

const languages = defineResource({
  key: "languages",
  singular: "Language",
  plural: "Languages",
  icon: Languages,
  endpoint: "/admin/profile/languages",
  readPermission: "profile:read",
  writePermission: "profile:write",
  unpaginated: true,

  columns: [
    { key: "name", label: "Language" },
    { key: "proficiency", label: "Proficiency" },
    { key: "code", label: "Code", hideBelow: "sm" },
  ],

  fields: [
    { kind: "text", name: "name", label: "Language", required: true },
    { kind: "text", name: "code", label: "Code", help: "ISO 639-1, e.g. uz, ru, en." },
    {
      kind: "text",
      name: "proficiency",
      label: "Proficiency",
      required: true,
      help: 'Free text — "Native", "C1", "B2" all coexist on real résumés.',
    },
    { kind: "number", name: "sort_order", label: "Sort order", min: 0 },
  ],

  schema: z.object({
    name: z.string().trim().min(1, "Required"),
    proficiency: z.string().trim().min(1, "Required"),
  }),

  defaults: { name: "", code: "", proficiency: "", sort_order: 0 },
});

// ---------------------------------------------------------------------------
// system
// ---------------------------------------------------------------------------

const messages = defineResource({
  key: "messages",
  singular: "Message",
  plural: "Inbox",
  icon: Mail,
  endpoint: "/admin/messages",
  readPermission: "messages:read",
  writePermission: "messages:read",

  columns: [
    { key: "name", label: "From" },
    { key: "subject", label: "Subject" },
    { key: "status", label: "Status", render: "badge" },
    { key: "email", label: "Email", render: "email", hideBelow: "lg" },
    { key: "spam_score", label: "Spam", render: "number", numeric: true, hideBelow: "lg" },
    { key: "created_at", label: "Received", render: "relative", hideBelow: "sm" },
  ],

  filters: [
    { kind: "search", name: "q", label: "Search", placeholder: "Name, email or subject" },
    {
      kind: "select",
      name: "status",
      label: "Status",
      options: [
        { value: "new", label: "New" },
        { value: "read", label: "Read" },
        { value: "replied", label: "Replied" },
        { value: "archived", label: "Archived" },
        { value: "spam", label: "Spam" },
      ],
    },
    { kind: "toggle", name: "include_spam", label: "Include spam" },
  ],

  /*
   Only the triage state is editable.

   The name, address, subject and body are a record of what somebody actually
   sent. A record that can be edited is not a record, so the API refuses those
   columns and the form does not offer them.
  */
  fields: [
    {
      kind: "select",
      name: "status",
      label: "Status",
      required: true,
      options: [
        { value: "new", label: "New" },
        { value: "read", label: "Read" },
        { value: "replied", label: "Replied" },
        { value: "archived", label: "Archived" },
        { value: "spam", label: "Spam" },
      ],
    },
    { kind: "textarea", name: "notes", label: "Notes", rows: 4, help: "Admin-only." },
  ],

  schema: z.object({
    status: z.enum(["new", "read", "replied", "archived", "spam"]),
    notes: z.string(),
  }),

  defaults: { status: "new", notes: "" },

  actions: [
    {
      id: "replied",
      label: "Mark replied",
      icon: Check,
      method: "PATCH",
      body: { status: "replied" },
      when: (row) => row.status !== "replied",
    },
    {
      id: "spam",
      label: "Mark as spam",
      icon: ShieldAlert,
      method: "PATCH",
      body: { status: "spam" },
      destructive: true,
      when: (row) => row.status !== "spam",
    },
  ],
});

const users = defineResource({
  key: "users",
  singular: "Account",
  plural: "Accounts",
  icon: Users,
  description: "Roles decide what each account can reach.",
  endpoint: "/admin/users",
  role: "admin",

  columns: [
    { key: "name", label: "Name" },
    { key: "email", label: "Email", render: "email" },
    { key: "roles", label: "Roles", render: "tags", hideBelow: "sm" },
    { key: "is_active", label: "Active", render: "boolean" },
    { key: "last_login_at", label: "Last seen", render: "relative", hideBelow: "lg" },
  ],

  fields: [
    { kind: "text", name: "name", label: "Name", required: true },
    { kind: "email", name: "email", label: "Email", required: true },
    {
      kind: "password",
      name: "password",
      label: "Password",
      help: "At least 12 characters. Leave blank when editing to keep the current one.",
    },
    {
      kind: "referenceList",
      name: "role_ids",
      label: "Roles",
      endpoint: "/admin/users/roles",
      help: "An account with no role can sign in and see nothing.",
    },
    { kind: "boolean", name: "is_active", label: "Active" },
  ],

  schema: z.object({
    name: z.string().trim().min(1, "Required"),
    email: z.email("Not a valid address"),
    role_ids: z.array(z.string()).min(1, "At least one role is required"),
  }),

  defaults: { name: "", email: "", password: "", role_ids: [], is_active: true },
});

const settings = defineResource({
  key: "settings",
  singular: "Setting",
  plural: "Settings",
  icon: Settings,
  description: "Content that changes without a deploy. Behaviour lives in environment config.",
  endpoint: "/admin/settings",
  role: "admin",
  unpaginated: true,

  columns: [
    { key: "label", label: "Setting" },
    { key: "value", label: "Value" },
    { key: "group", label: "Group", render: "badge", hideBelow: "sm" },
    { key: "kind", label: "Type", hideBelow: "md" },
    { key: "is_public", label: "Public", render: "boolean", hideBelow: "lg" },
  ],

  // Settings are edited through their own screen, which submits the whole batch:
  // the API validates each value against its declared kind and writes nothing if
  // anything fails.
  fields: [],
  schema: z.object({}),
});

// ---------------------------------------------------------------------------
// registry
// ---------------------------------------------------------------------------

const all: Resource[] = [
  projects, posts, comments, categories, tags, media,
  skillGroups, skills, experiences, education, timeline, certificates,
  testimonials, socialLinks, languages,
  messages, users, settings,
];

const byKey = new Map(all.map((resource) => [resource.key, resource]));

/** Resolve a resource key. Throws on an unknown one — a routing mistake. */
export function getResource(key: string): Resource {
  const resource = byKey.get(key);
  if (!resource) {
    throw new Error(
      `unknown admin resource "${key}" — known keys: ${[...byKey.keys()].join(", ")}`,
    );
  }
  return resource;
}

/** Every resource, for tests and for the profile screen's tabs. */
export const resources = all;

/** The profile screen groups several resources under one route. */
export const profileResourceKeys = [
  "skill-groups", "skills", "experiences", "education",
  "timeline", "certificates", "testimonials", "social-links", "languages",
] as const;
