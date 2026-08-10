import { Suspense } from "react";
import type { Metadata } from "next";
import { Mail, MapPin, Phone, Printer } from "lucide-react";
import { Badge, Card, Container, Divider, Section, Skeleton } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import { ExperienceList } from "@/features/resume/experience-list";
import { PrintButton } from "@/features/resume/print-button";
import { getProfile } from "@/lib/api/queries";
import { setting, SETTINGS } from "@/lib/settings";
import { formatMonthYear } from "@/lib/utils";
import { breadcrumbJsonLd, JsonLd } from "@/lib/seo/jsonld";

export const metadata: Metadata = {
  title: "Résumé",
  description:
    "Shohrux Abdullaev — full-stack engineer. Experience, skills, education and contact details.",
  alternates: { canonical: "/resume" },
};

/**
 * The résumé page.
 *
 * Rendered as HTML with a print stylesheet rather than served as a PDF. Three reasons:
 * the content stays a single source of truth with the rest of the site, it is
 * indexable and linkable, and it is accessible — a PDF is frequently the least
 * accessible artefact in a job application.
 *
 * `Ctrl+P` produces a clean document via the `@media print` rules in styles/base.css,
 * which strip the navigation, the backgrounds and the interactive affordances.
 */
export default function ResumePage() {
  return (
    <>
      <JsonLd
        data={breadcrumbJsonLd([
          { name: "Home", path: "/" },
          { name: "Résumé", path: "/resume" },
        ])}
      />
      <Suspense fallback={<ResumeSkeleton />}>
        <ResumeContent />
      </Suspense>
    </>
  );
}

async function ResumeContent() {
  const profile = await getProfile();
  const { settings } = profile;

  const email = setting(settings, SETTINGS.contactEmail);
  const phone = setting(settings, SETTINGS.contactPhone);
  const location = setting(settings, SETTINGS.contactLocation);
  const bio = setting(settings, SETTINGS.aboutBio);

  const httpLinks = profile.social_links.filter((link) => link.url.startsWith("http"));

  return (
    <Section spacing="tight">
      <Container size="narrow">
        <article className="flex flex-col gap-8">
          {/* Header */}
          <header className="flex flex-col gap-4">
            <div className="flex flex-wrap items-start justify-between gap-4">
              <div className="flex flex-col gap-1">
                <h1 className="text-3xl font-semibold tracking-tight text-foreground">
                  Shohrux Abdullaev
                </h1>
                <p className="text-base text-brand-fg">
                  Full-Stack Engineer · FinTech, EdTech & Enterprise
                </p>
              </div>
              {/* `print:hidden` — a printed page does not need a print button. */}
              <div className="print:hidden">
                <PrintButton />
              </div>
            </div>

            <ul className="flex flex-wrap gap-x-5 gap-y-2 text-sm text-muted-foreground">
              {location && (
                <li className="inline-flex items-center gap-1.5">
                  <MapPin aria-hidden className="size-3.5" />
                  {location}
                </li>
              )}
              {email && (
                <li className="inline-flex items-center gap-1.5">
                  <Mail aria-hidden className="size-3.5" />
                  <a
                    href={`mailto:${email}`}
                    className="rounded outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    {email}
                  </a>
                </li>
              )}
              {phone && (
                <li className="inline-flex items-center gap-1.5">
                  <Phone aria-hidden className="size-3.5" />
                  <a
                    href={`tel:${phone.replace(/\s/g, "")}`}
                    className="rounded outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    {phone}
                  </a>
                </li>
              )}
            </ul>

            {httpLinks.length > 0 && (
              <ul className="flex flex-wrap gap-x-5 gap-y-2 text-sm">
                {httpLinks.map((link) => (
                  <li key={link.id}>
                    <a
                      href={link.url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="rounded text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      {/*
                        The printed version needs the URL, because a printed
                        hyperlink is unusable — but on screen the handle reads better.
                        `print:inline`/`print:hidden` swaps them.
                      */}
                      <span className="print:hidden">
                        {link.label}
                        {link.handle ? ` · ${link.handle}` : ""}
                      </span>
                      <span className="hidden print:inline">{link.url}</span>
                    </a>
                  </li>
                ))}
              </ul>
            )}
          </header>

          {bio && (
            <>
              <Divider />
              <section aria-labelledby="resume-summary" className="flex flex-col gap-2">
                <h2
                  id="resume-summary"
                  className="text-xs font-semibold uppercase tracking-wider text-brand-fg"
                >
                  Summary
                </h2>
                <p className="text-pretty text-sm leading-relaxed text-muted-foreground">
                  {bio}
                </p>
              </section>
            </>
          )}

          <Divider />

          <section aria-labelledby="resume-experience" className="flex flex-col gap-4">
            <h2
              id="resume-experience"
              className="text-xs font-semibold uppercase tracking-wider text-brand-fg"
            >
              Experience
            </h2>
            <ExperienceList experiences={profile.experiences} />
          </section>

          <Divider />

          <section aria-labelledby="resume-skills" className="flex flex-col gap-4">
            <h2
              id="resume-skills"
              className="text-xs font-semibold uppercase tracking-wider text-brand-fg"
            >
              Skills
            </h2>
            <dl className="flex flex-col gap-3">
              {profile.skill_groups.map((group) => (
                <div
                  key={group.id}
                  className="flex flex-col gap-1.5 sm:flex-row sm:gap-4"
                >
                  <dt className="w-full shrink-0 text-sm font-medium text-foreground sm:w-40">
                    {group.name}
                  </dt>
                  <dd className="flex flex-wrap gap-1.5">
                    {group.skills.map((skill) => (
                      <Badge
                        key={skill.id}
                        variant={skill.featured ? "brand" : "outline"}
                        size="sm"
                      >
                        {skill.name}
                      </Badge>
                    ))}
                  </dd>
                </div>
              ))}
            </dl>
          </section>

          <Divider />

          <div className="grid grid-cols-1 gap-8 sm:grid-cols-2">
            <section aria-labelledby="resume-education" className="flex flex-col gap-4">
              <h2
                id="resume-education"
                className="text-xs font-semibold uppercase tracking-wider text-brand-fg"
              >
                Education
              </h2>
              <ul className="flex flex-col gap-4">
                {profile.education.map((entry) => (
                  <li key={entry.id} className="flex flex-col gap-0.5">
                    <p className="text-sm font-medium text-foreground">
                      {entry.institution}
                    </p>
                    {(entry.degree || entry.field) && (
                      <p className="text-sm text-muted-foreground">
                        {[entry.degree, entry.field].filter(Boolean).join(" · ")}
                      </p>
                    )}
                    <p className="font-mono text-xs tabular-nums text-subtle-foreground">
                      {entry.expected
                        ? // "Expected", not a completion date. An in-progress degree
                          // presented as awarded is a misrepresentation.
                          `Expected ${entry.description?.match(/\b(20\d{2})\b/)?.[1] ?? entry.started_at.slice(0, 4)}`
                        : `${formatMonthYear(entry.started_at)} — ${
                            entry.ended_at ? formatMonthYear(entry.ended_at) : "Present"
                          }`}
                    </p>
                  </li>
                ))}
              </ul>
            </section>

            <section aria-labelledby="resume-languages" className="flex flex-col gap-4">
              <h2
                id="resume-languages"
                className="text-xs font-semibold uppercase tracking-wider text-brand-fg"
              >
                Languages
              </h2>
              <dl className="flex flex-col gap-2">
                {profile.languages.map((language) => (
                  <div
                    key={language.id}
                    className="flex items-baseline justify-between gap-3"
                  >
                    <dt className="text-sm text-muted-foreground">{language.name}</dt>
                    <dd className="font-mono text-xs text-subtle-foreground">
                      {language.proficiency}
                    </dd>
                  </div>
                ))}
              </dl>
            </section>
          </div>

          {/*
            Certificates render only when the table has entries. It seeds empty
            because the résumé lists none, and inventing a credential is fraud.
          */}
          {profile.certificates.length > 0 && (
            <>
              <Divider />
              <section
                aria-labelledby="resume-certificates"
                className="flex flex-col gap-4"
              >
                <h2
                  id="resume-certificates"
                  className="text-xs font-semibold uppercase tracking-wider text-brand-fg"
                >
                  Certificates
                </h2>
                <ul className="flex flex-col gap-3">
                  {profile.certificates.map((certificate) => (
                    <li key={certificate.id} className="flex flex-col gap-0.5">
                      <p className="text-sm font-medium text-foreground">
                        {certificate.name}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        {certificate.issuer} ·{" "}
                        <time dateTime={certificate.issued_at}>
                          {formatMonthYear(certificate.issued_at)}
                        </time>
                      </p>
                      {certificate.credential_url && (
                        <a
                          href={certificate.credential_url}
                          target="_blank"
                          rel="noopener noreferrer"
                          className="w-fit rounded text-xs text-brand-fg outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
                        >
                          Verify credential
                        </a>
                      )}
                    </li>
                  ))}
                </ul>
              </section>
            </>
          )}
        </article>

        <Reveal className="print:hidden">
          <Card className="mt-10 flex flex-col gap-2 border-dashed p-5">
            <p className="inline-flex items-center gap-2 text-sm font-medium text-foreground">
              <Printer aria-hidden className="size-4 text-brand-fg" />
              This page is print-ready
            </p>
            <p className="text-sm leading-relaxed text-muted-foreground">
              Printing or saving to PDF produces a clean single-column document —
              navigation, backgrounds and interactive elements are stripped by the print
              stylesheet, and external links print as full URLs.
            </p>
          </Card>
        </Reveal>
      </Container>
    </Section>
  );
}

function ResumeSkeleton() {
  return (
    <Section spacing="tight" aria-hidden>
      <Container size="narrow">
        <div className="flex flex-col gap-6">
          <Skeleton className="h-9 w-72" />
          <Skeleton className="h-4 w-96" />
          <Skeleton className="h-3 w-64" />
          <Skeleton style={{ height: 400 }} className="w-full rounded-xl" />
        </div>
      </Container>
    </Section>
  );
}
