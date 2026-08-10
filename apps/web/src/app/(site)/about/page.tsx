import { Suspense } from "react";
import type { Metadata } from "next";
import { Quote } from "lucide-react";
import { Card, Container, Section, SectionHeading, Skeleton } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import { Markdown } from "@/components/markdown";
import { TechStack } from "@/features/home/tech-stack";
import { Education } from "@/features/home/education";
import { ExperienceList } from "@/features/resume/experience-list";
import { getProfile } from "@/lib/api/queries";
import { setting, settingBool, SETTINGS } from "@/lib/settings";
import { breadcrumbJsonLd, JsonLd } from "@/lib/seo/jsonld";

export const metadata: Metadata = {
  title: "About",
  description:
    "Full-stack engineer with 3+ years across FinTech, EdTech and enterprise software — from Frontend Developer to Engineering Team Lead, with a specialisation in LLM tooling.",
  alternates: { canonical: "/about" },
};

export default function AboutPage() {
  return (
    <>
      <JsonLd
        data={breadcrumbJsonLd([
          { name: "Home", path: "/" },
          { name: "About", path: "/about" },
        ])}
      />
      <Suspense fallback={<AboutSkeleton />}>
        <AboutContent />
      </Suspense>
    </>
  );
}

async function AboutContent() {
  const profile = await getProfile();
  const { settings } = profile;

  const bio = setting(settings, SETTINGS.aboutBio);
  const philosophy = setting(settings, SETTINGS.aboutPhilosophy);

  /**
   * Testimonials render only when there are real ones.
   *
   * Two conditions, both required: the feature flag, and a non-empty list. The table
   * seeds empty on purpose — a fabricated testimonial attributes words to a named
   * person who never said them — and the section is ABSENT rather than showing "no
   * testimonials yet". An empty-state message advertises a gap; a missing section
   * reads as a deliberate choice.
   */
  const showTestimonials =
    settingBool(settings, SETTINGS.featureTestimonials, true) &&
    profile.testimonials.length > 0;

  return (
    <>
      <Section labelledBy="about-heading" spacing="tight">
        <Container size="narrow">
          <div className="flex flex-col gap-8">
            <SectionHeading
              id="about-heading"
              as="h1"
              eyebrow="About"
              title="Shohrux Abdullaev"
              description={bio}
            />

            {philosophy && (
              <Reveal>
                <Card className="flex flex-col gap-3 p-6">
                  <h2 className="text-sm font-semibold uppercase tracking-wider text-brand-fg">
                    How I work
                  </h2>
                  <div className="prose">
                    <Markdown source={philosophy} />
                  </div>
                </Card>
              </Reveal>
            )}
          </div>
        </Container>
      </Section>

      <Section labelledBy="experience-heading" className="bg-surface">
        <Container size="narrow">
          <div className="flex flex-col gap-10">
            <SectionHeading
              id="experience-heading"
              eyebrow="Experience"
              title="Where I've worked"
              description="Four roles, with the outcomes each one produced. The BM-Agency lead role ran concurrently with REALSOFT."
            />
            <ExperienceList experiences={profile.experiences} />
          </div>
        </Container>
      </Section>

      <TechStack groups={profile.skill_groups} />

      <Education education={profile.education} languages={profile.languages} />

      {showTestimonials && (
        <Section labelledBy="testimonials-heading" className="bg-surface">
          <Container size="narrow">
            <div className="flex flex-col gap-10">
              <SectionHeading
                id="testimonials-heading"
                eyebrow="References"
                title="What colleagues say"
              />
              <ul className="flex flex-col gap-4">
                {profile.testimonials.map((testimonial, index) => (
                  <Reveal as="li" key={testimonial.id} delay={index * 70}>
                    <Card className="flex flex-col gap-4 p-6">
                      <Quote aria-hidden className="size-5 text-brand-fg" />
                      <blockquote className="text-pretty text-base leading-relaxed text-foreground">
                        {testimonial.quote}
                      </blockquote>
                      <footer className="text-sm text-muted-foreground">
                        <cite className="not-italic font-medium text-foreground">
                          {testimonial.author_name}
                        </cite>
                        {(testimonial.author_title || testimonial.author_company) && (
                          <span className="block text-subtle-foreground">
                            {[testimonial.author_title, testimonial.author_company]
                              .filter(Boolean)
                              .join(", ")}
                          </span>
                        )}
                      </footer>
                    </Card>
                  </Reveal>
                ))}
              </ul>
            </div>
          </Container>
        </Section>
      )}
    </>
  );
}

function AboutSkeleton() {
  return (
    <Section spacing="tight" aria-hidden>
      <Container size="narrow">
        <div className="flex flex-col gap-6">
          <Skeleton className="h-3 w-16" />
          <Skeleton className="h-10 w-80" />
          <Skeleton className="h-4 w-full" />
          <Skeleton className="h-4 w-11/12" />
          <Skeleton className="h-4 w-3/4" />
          <Skeleton style={{ height: 180 }} className="w-full rounded-xl" />
        </div>
      </Container>
    </Section>
  );
}
