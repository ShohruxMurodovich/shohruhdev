/**
 * Setting keys, mirroring the constants in apps/api/internal/domain/settings.go.
 *
 * Named constants rather than string literals at call sites, for one reason: a typo
 * in `profile.settings["hero.headine"]` is not a type error and not a runtime error.
 * It silently returns undefined, the fallback renders, and the page looks fine while
 * the value an editor set in the admin panel is quietly ignored. That is the kind of
 * bug that survives a release.
 *
 * These must stay in step with the Go constants. The seed command writes exactly
 * these keys, so `make seed` is the check: a key that does not exist here will not be
 * read, and one that does not exist there resolves to its fallback.
 */
export const SETTINGS = {
  siteTitle: "site.title",
  siteDescription: "site.description",
  siteKeywords: "site.keywords",
  siteAuthor: "site.author",
  ogImage: "site.og_image",

  heroHeadline: "hero.headline",
  heroSubhead: "hero.subheadline",
  heroTypingWords: "hero.typing_words",
  heroAvailability: "hero.availability",

  aboutBio: "about.bio",
  aboutPhilosophy: "about.philosophy",
  aboutPhoto: "about.photo",

  contactEmail: "contact.email",
  contactPhone: "contact.phone",
  contactLocation: "contact.location",
  contactTimezone: "contact.timezone",

  resumeMediaId: "resume.media_id",

  featureComments: "feature.comments_enabled",
  featureTestimonials: "feature.testimonials_enabled",
  featureAnalytics: "feature.analytics_enabled",
} as const;

export type SettingKey = (typeof SETTINGS)[keyof typeof SETTINGS];

/** Read a setting with a fallback. Empty strings count as absent. */
export function setting(
  settings: Record<string, string>,
  key: SettingKey,
  fallback = "",
): string {
  const value = settings[key];
  return value === undefined || value === "" ? fallback : value;
}

/**
 * Read a boolean setting.
 *
 * A malformed value returns the fallback rather than throwing. A bad setting must
 * degrade to the default — the whole reason settings live in the database rather than
 * the environment is that a wrong value has to be survivable.
 */
export function settingBool(
  settings: Record<string, string>,
  key: SettingKey,
  fallback = false,
): boolean {
  const value = settings[key];
  if (value === undefined) return fallback;
  switch (value.toLowerCase()) {
    case "true":
    case "1":
    case "yes":
    case "on":
      return true;
    case "false":
    case "0":
    case "no":
    case "off":
      return false;
    default:
      return fallback;
  }
}

/** Read a comma-separated setting as a trimmed list, e.g. the hero typing words. */
export function settingList(
  settings: Record<string, string>,
  key: SettingKey,
  fallback: string[] = [],
): string[] {
  const raw = settings[key];
  if (!raw) return fallback;
  const items = raw
    .split(",")
    .map((item) => item.trim())
    .filter(Boolean);
  return items.length > 0 ? items : fallback;
}
