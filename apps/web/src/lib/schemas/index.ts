import { z } from "zod";

/**
 * Response schemas mirroring the Go DTOs in
 * apps/api/internal/transport/http/dto.
 *
 * Hand-written rather than generated from OpenAPI, for now. The generated client
 * lands in packages/api-client once the spec covers the admin surface too; until
 * then these are small enough to keep in step by hand, and a hand-written schema can
 * carry the `.transform()` calls that make the shapes pleasant to consume — a
 * generated one cannot.
 *
 * `.catch()` is used deliberately on presentational-only fields. A missing icon name
 * should not blank a page; a missing slug should. The distinction is per field, not
 * per schema.
 */

/** A date-only string, `YYYY-MM-DD`. */
export const dateSchema = z
  .string()
  .regex(/^\d{4}-\d{2}-\d{2}$/, "expected a YYYY-MM-DD date");

export const mediaSchema = z.object({
  id: z.string(),
  url: z.string(),
  alt: z.string(),
  width: z.number(),
  height: z.number(),
  blur_data_url: z.string().optional(),
  caption: z.string().optional(),
  mime_type: z.string(),
  size_bytes: z.number(),
});
export type Media = z.infer<typeof mediaSchema>;

export const categorySchema = z.object({
  id: z.string(),
  slug: z.string(),
  name: z.string(),
  icon: z.string().optional(),
  count: z.number(),
});
export type Category = z.infer<typeof categorySchema>;

export const projectMetricSchema = z.object({
  label: z.string(),
  value: z.string(),
  icon: z.string().optional(),
});
export type ProjectMetric = z.infer<typeof projectMetricSchema>;

export const projectCardSchema = z.object({
  id: z.string(),
  slug: z.string(),
  title: z.string(),
  summary: z.string(),
  role: z.string().optional(),
  company: z.string().optional(),
  tech_stack: z.array(z.string()),
  metrics: z.array(projectMetricSchema),
  category: categorySchema.nullable(),
  cover_image: mediaSchema.nullable(),
  repo_url: z.string().optional(),
  live_url: z.string().optional(),
  case_study_url: z.string().optional(),
  featured: z.boolean(),
  started_at: dateSchema.nullable(),
  ended_at: dateSchema.nullable(),
  ongoing: z.boolean(),
  view_count: z.number(),
  updated_at: z.string(),
});
export type ProjectCard = z.infer<typeof projectCardSchema>;

export const projectImageSchema = z.object({
  media: mediaSchema.nullable(),
  caption: z.string().optional(),
  alt: z.string(),
});

export const projectDetailSchema = projectCardSchema.extend({
  problem: z.string().optional(),
  solution: z.string().optional(),
  challenges: z.string().optional(),
  architecture: z.string().optional(),
  images: z.array(projectImageSchema),
  meta_title: z.string(),
  meta_description: z.string(),
});
export type ProjectDetail = z.infer<typeof projectDetailSchema>;

export const projectFiltersSchema = z.object({
  categories: z.array(categorySchema),
  tech: z.array(z.string()),
});
export type ProjectFilters = z.infer<typeof projectFiltersSchema>;

// ---------------------------------------------------------------------------
// profile
// ---------------------------------------------------------------------------

export const skillSchema = z.object({
  id: z.string(),
  name: z.string(),
  icon: z.string().optional(),
  level: z.number(),
  years: z.number().optional(),
  featured: z.boolean(),
});
export type Skill = z.infer<typeof skillSchema>;

export const skillGroupSchema = z.object({
  id: z.string(),
  slug: z.string(),
  name: z.string(),
  icon: z.string().optional(),
  skills: z.array(skillSchema),
});
export type SkillGroup = z.infer<typeof skillGroupSchema>;

export const experienceSchema = z.object({
  id: z.string(),
  company: z.string(),
  title: z.string(),
  location: z.string().optional(),
  employment_type: z.string().optional(),
  summary: z.string().optional(),
  highlights: z.array(z.string()),
  tech_stack: z.array(z.string()),
  company_url: z.string().optional(),
  company_logo: mediaSchema.nullable(),
  started_at: dateSchema,
  ended_at: dateSchema.nullable(),
  current: z.boolean(),
  duration_months: z.number(),
});
export type Experience = z.infer<typeof experienceSchema>;

export const educationSchema = z.object({
  id: z.string(),
  institution: z.string(),
  degree: z.string().optional(),
  field: z.string().optional(),
  location: z.string().optional(),
  description: z.string().optional(),
  grade: z.string().optional(),
  started_at: dateSchema,
  ended_at: dateSchema.nullable(),
  expected: z.boolean(),
  logo: mediaSchema.nullable(),
});
export type Education = z.infer<typeof educationSchema>;

export const certificateSchema = z.object({
  id: z.string(),
  name: z.string(),
  issuer: z.string(),
  description: z.string().optional(),
  credential_id: z.string().optional(),
  credential_url: z.string().optional(),
  issued_at: dateSchema,
  expires_at: dateSchema.nullable(),
  expired: z.boolean(),
  image: mediaSchema.nullable(),
});
export type Certificate = z.infer<typeof certificateSchema>;

export const testimonialSchema = z.object({
  id: z.string(),
  author_name: z.string(),
  author_title: z.string().optional(),
  author_company: z.string().optional(),
  author_url: z.string().optional(),
  avatar: mediaSchema.nullable(),
  quote: z.string(),
  rating: z.number(),
  received_at: dateSchema.nullable(),
  featured: z.boolean(),
});
export type Testimonial = z.infer<typeof testimonialSchema>;

export const timelineKindSchema = z.enum([
  "work",
  "education",
  "achievement",
  "project",
  "certificate",
]);
export type TimelineKind = z.infer<typeof timelineKindSchema>;

export const timelineEntrySchema = z.object({
  id: z.string(),
  kind: timelineKindSchema,
  title: z.string(),
  subtitle: z.string().optional(),
  description: z.string().optional(),
  icon: z.string().optional(),
  url: z.string().optional(),
  occurred_at: dateSchema,
  ended_at: dateSchema.nullable(),
  milestone: z.boolean(),
});
export type TimelineEntry = z.infer<typeof timelineEntrySchema>;

export const languageSchema = z.object({
  id: z.string(),
  name: z.string(),
  code: z.string().optional(),
  proficiency: z.string().optional(),
});
export type Language = z.infer<typeof languageSchema>;

export const socialPlatformSchema = z.enum([
  "github",
  "linkedin",
  "telegram",
  "email",
  "twitter",
  "website",
  "phone",
]);
export type SocialPlatform = z.infer<typeof socialPlatformSchema>;

export const socialLinkSchema = z.object({
  id: z.string(),
  /**
   * `.catch("website")` rather than a hard failure. A platform added to the database
   * before this enum knows about it should render as a generic link, not take down
   * the footer of every page.
   */
  platform: socialPlatformSchema.catch("website"),
  label: z.string().optional(),
  url: z.string(),
  handle: z.string().optional(),
  icon: z.string().optional(),
  primary: z.boolean(),
});
export type SocialLink = z.infer<typeof socialLinkSchema>;

export const profileSchema = z.object({
  skill_groups: z.array(skillGroupSchema),
  experiences: z.array(experienceSchema),
  education: z.array(educationSchema),
  certificates: z.array(certificateSchema),
  testimonials: z.array(testimonialSchema),
  languages: z.array(languageSchema),
  social_links: z.array(socialLinkSchema),
  timeline: z.array(timelineEntrySchema),
  settings: z.record(z.string(), z.string()),
});
export type Profile = z.infer<typeof profileSchema>;

export const statsSchema = z.object({
  years_experience: z.number(),
  project_count: z.number(),
  company_count: z.number(),
  tech_count: z.number(),
});
export type Stats = z.infer<typeof statsSchema>;

export const settingsSchema = z.record(z.string(), z.string());
export type Settings = z.infer<typeof settingsSchema>;

// ---------------------------------------------------------------------------
// github
// ---------------------------------------------------------------------------

export const contributionDaySchema = z.object({
  date: dateSchema,
  count: z.number(),
  level: z.number().min(0).max(4),
});

export const contributionCalendarSchema = z.object({
  total_contributions: z.number(),
  weeks: z.array(z.object({ days: z.array(contributionDaySchema) })),
  from: dateSchema,
  to: dateSchema,
});
export type ContributionCalendar = z.infer<typeof contributionCalendarSchema>;

export const repositorySchema = z.object({
  name: z.string(),
  full_name: z.string(),
  description: z.string(),
  url: z.string(),
  homepage_url: z.string().optional(),
  language: z.string().optional(),
  language_color: z.string().optional(),
  stars: z.number(),
  forks: z.number(),
  open_issues: z.number(),
  topics: z.array(z.string()),
  archived: z.boolean(),
  pushed_at: dateSchema,
});
export type Repository = z.infer<typeof repositorySchema>;

export const languageStatSchema = z.object({
  name: z.string(),
  color: z.string(),
  bytes: z.number(),
  percent: z.number(),
});
export type LanguageStat = z.infer<typeof languageStatSchema>;

export const commitSchema = z.object({
  sha: z.string(),
  short_sha: z.string(),
  message: z.string(),
  url: z.string(),
  repository: z.string(),
  additions: z.number(),
  deletions: z.number(),
  committed_at: z.string(),
});
export type Commit = z.infer<typeof commitSchema>;

export const githubActivitySchema = z.object({
  username: z.string(),
  calendar: contributionCalendarSchema.nullable(),
  repositories: z.array(repositorySchema),
  pinned: z.array(repositorySchema),
  languages: z.array(languageStatSchema),
  commits: z.array(commitSchema),
  fetched_at: z.string(),
});
export type GitHubActivity = z.infer<typeof githubActivitySchema>;

// ---------------------------------------------------------------------------
// contact
// ---------------------------------------------------------------------------

/**
 * The contact form's client-side schema.
 *
 * These rules intentionally MIRROR the Go use case rather than replacing it. The
 * client copy exists to give instant feedback without a round trip; the server copy
 * is the one that actually enforces anything, because a client check is a courtesy
 * to honest users and no obstacle to anyone else. Where the two disagree, the server
 * wins and its per-field errors are rendered.
 */
export const contactFormSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Please enter your name")
    .max(200, "That name is too long"),
  email: z
    .string()
    .trim()
    .min(1, "Please enter your email")
    .max(320, "That email address is too long")
    // Matching the API's deliberately permissive shape check. A stricter pattern
    // rejects valid addresses — plus tags, apostrophes, new TLDs — far more often
    // than it catches a typo, and rejecting a real client is the expensive failure.
    .regex(/^[^@\s]+@[^@\s]+\.[^@\s]+$/, "That does not look like an email address"),
  subject: z.string().trim().max(300, "That subject is too long").optional(),
  message: z
    .string()
    .trim()
    .min(10, "Please write at least a sentence")
    .max(10_000, "That message is too long"),
  company: z.string().trim().max(200).optional(),
  budget: z.string().trim().max(100).optional(),
  /** The honeypot. Hidden from humans; bots fill it. Must stay empty. */
  website: z.string().max(0).optional(),
});
export type ContactFormValues = z.infer<typeof contactFormSchema>;

export const contactResponseSchema = z.object({
  id: z.string(),
  message: z.string(),
});
