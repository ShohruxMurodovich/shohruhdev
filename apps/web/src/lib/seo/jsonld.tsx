import { siteUrl } from "@/lib/env";
import type { Experience, PostDetail, Profile, ProjectDetail } from "@/lib/schemas";

/**
 * JSON-LD structured data.
 *
 * Emitted as `<script type="application/ld+json">`. The type matters: a browser does
 * not execute it, so the content is data rather than code — but it still has to be
 * serialised safely, which is what the escaping in JsonLd handles.
 */

/**
 * Renders a JSON-LD block.
 *
 * The `</script>` escape is the one thing that can go wrong here and it is not
 * theoretical: project summaries and case-study prose come from the database, so a
 * value containing `</script>` would terminate the script element early and inject
 * whatever followed as markup. JSON.stringify does not escape it, because inside JSON
 * it is not special — it is only special to the HTML parser that sees it first.
 *
 * `<` → `<` is valid JSON and inert to the HTML tokeniser.
 */
export function JsonLd({ data }: { data: object }) {
  return (
    <script
      type="application/ld+json"
      // dangerouslySetInnerHTML is the only way to emit ld+json — React escapes text
      // children, which would turn the JSON into displayed text. Safe here because the
      // payload is JSON.stringify output with `<` escaped, so it cannot break out of
      // the script element.
      dangerouslySetInnerHTML={{
        __html: JSON.stringify(data).replace(/</g, "\\u003c"),
      }}
    />
  );
}

/**
 * The Person entity for the site owner.
 *
 * `sameAs` is the important field: it links this identity to the GitHub and LinkedIn
 * profiles, which is how a search engine connects the three into one entity rather
 * than three unrelated pages that happen to share a name.
 */
export function personJsonLd(profile: Profile) {
  const social = profile.social_links
    .filter((link) => link.url.startsWith("http"))
    .map((link) => link.url);

  const currentRole = profile.experiences.find((role) => role.current);

  return {
    "@context": "https://schema.org",
    "@type": "Person",
    "@id": `${siteUrl}/#person`,
    name: "Shohrux Abdullaev",
    url: siteUrl,
    jobTitle: currentRole?.title ?? "Full Stack Developer",
    description: profile.settings["about.bio"] ?? undefined,
    address: {
      "@type": "PostalAddress",
      addressLocality: "Tashkent",
      addressCountry: "UZ",
    },
    email: profile.settings["contact.email"]
      ? `mailto:${profile.settings["contact.email"]}`
      : undefined,
    sameAs: social.length > 0 ? social : undefined,
    worksFor: currentRole
      ? { "@type": "Organization", name: currentRole.company }
      : undefined,
    alumniOf: profile.education.map((entry) => ({
      "@type": "EducationalOrganization",
      name: entry.institution,
    })),
    knowsAbout: profile.skill_groups.flatMap((group) =>
      group.skills.map((skill) => skill.name),
    ),
    knowsLanguage: profile.languages.map((language) => ({
      "@type": "Language",
      name: language.name,
      alternateName: language.code || undefined,
    })),
  };
}

/**
 * A project as a CreativeWork.
 *
 * SoftwareApplication would be wrong for most of these: it implies something a
 * visitor can install or use, and a fuel-card reconciliation pipeline is neither.
 * CreativeWork is the honest type for a described piece of work.
 */
export function projectJsonLd(project: ProjectDetail) {
  return {
    "@context": "https://schema.org",
    "@type": "CreativeWork",
    "@id": `${siteUrl}/projects/${project.slug}#project`,
    name: project.title,
    description: project.summary,
    url: `${siteUrl}/projects/${project.slug}`,
    author: { "@id": `${siteUrl}/#person` },
    dateCreated: project.started_at ?? undefined,
    // Only when the work has actually finished. Emitting today's date for ongoing
    // work would claim a completion that has not happened.
    dateModified: project.ended_at ?? undefined,
    keywords: project.tech_stack.join(", "),
    image: project.cover_image?.url,
    about: project.category
      ? { "@type": "Thing", name: project.category.name }
      : undefined,
  };
}

/**
 * A blog post as a BlogPosting.
 *
 * BlogPosting rather than the broader Article, because it is the type Google's
 * article structured-data documentation names for exactly this and it inherits
 * everything Article defines.
 *
 * `wordCount` is deliberately absent. It would have to be recomputed here from a
 * body this function does not have — the file-sourced posts do not carry one — and
 * an estimate presented as a count is worse than no field.
 */
export function articleJsonLd(post: PostDetail) {
  return {
    "@context": "https://schema.org",
    "@type": "BlogPosting",
    "@id": `${siteUrl}/blog/${post.slug}#post`,
    headline: post.title,
    description: post.meta_description,
    url: `${siteUrl}/blog/${post.slug}`,
    datePublished: post.published_at,
    dateModified: post.updated_at,
    author: { "@id": `${siteUrl}/#person` },
    // Same entity as the author on a personal site. Stated anyway, because Google
    // treats a missing publisher on a BlogPosting as an eligibility warning.
    publisher: { "@id": `${siteUrl}/#person` },
    // Tells a crawler which URL is canonical for this content, which matters once
    // the same article is reachable through a tag or category filter.
    mainEntityOfPage: { "@type": "WebPage", "@id": `${siteUrl}/blog/${post.slug}` },
    keywords: post.tags.map((tag) => tag.name).join(", "),
    // The generated OG image, which every post has — so this is never undefined.
    image: `${siteUrl}/blog/${post.slug}/opengraph-image`,
    articleSection: post.category?.name,
    timeRequired: `PT${post.reading_minutes}M`,
    commentCount: post.comment_count,
    inLanguage: "en",
  };
}

/** Breadcrumbs, so search results show a path rather than a bare URL. */
export function breadcrumbJsonLd(trail: { name: string; path: string }[]): object {
  return {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: trail.map((entry, index) => ({
      "@type": "ListItem",
      // 1-based. Schema.org requires it, and a 0-based list is silently ignored.
      position: index + 1,
      name: entry.name,
      item: `${siteUrl}${entry.path}`,
    })),
  };
}

/** An ItemList for a collection page. */
export function itemListJsonLd(
  items: { name: string; url: string; description?: string }[],
): object {
  return {
    "@context": "https://schema.org",
    "@type": "ItemList",
    numberOfItems: items.length,
    itemListElement: items.map((item, index) => ({
      "@type": "ListItem",
      position: index + 1,
      name: item.name,
      url: item.url,
      description: item.description,
    })),
  };
}

/**
 * The site itself, with a ProfilePage wrapper.
 *
 * ProfilePage rather than WebSite for the landing page: this site is about a person,
 * and the type tells a search engine to treat the Person entity as its subject rather
 * than as incidental markup.
 */
export function profilePageJsonLd(profile: Profile) {
  return {
    "@context": "https://schema.org",
    "@type": "ProfilePage",
    "@id": `${siteUrl}/#profilepage`,
    url: siteUrl,
    name: "Shohrux Abdullaev — Full-Stack Engineer",
    mainEntity: { "@id": `${siteUrl}/#person` },
    hasPart: profile.experiences.map(occupationFrom),
  };
}

function occupationFrom(role: Experience) {
  return {
    "@type": "OrganizationRole",
    roleName: role.title,
    startDate: role.started_at,
    endDate: role.ended_at ?? undefined,
    memberOf: { "@type": "Organization", name: role.company },
  };
}
