import { Suspense } from "react";
import type { Metadata } from "next";
import { Clock, Mail, MapPin } from "lucide-react";
import { Card, Container, Section, SectionHeading, Skeleton } from "@/components/ui";
import { SocialLinks } from "@/components/layout/social-links";
import { ContactForm } from "@/features/contact/contact-form";
import { getProfile } from "@/lib/api/queries";
import { setting, SETTINGS } from "@/lib/settings";
import { breadcrumbJsonLd, JsonLd } from "@/lib/seo/jsonld";

export const metadata: Metadata = {
  title: "Contact",
  description:
    "Get in touch about senior full-stack or engineering-lead roles, or about a project. Based in Tashkent, Uzbekistan (UTC+5).",
  alternates: { canonical: "/contact" },
};

export default function ContactPage() {
  return (
    <>
      <JsonLd
        data={breadcrumbJsonLd([
          { name: "Home", path: "/" },
          { name: "Contact", path: "/contact" },
        ])}
      />
      <Section labelledBy="contact-heading" spacing="tight">
        <Container>
          <div className="grid grid-cols-1 gap-10 lg:grid-cols-[1fr_320px] lg:gap-16">
            <div className="flex flex-col gap-8">
              <SectionHeading
                id="contact-heading"
                as="h1"
                eyebrow="Contact"
                title="Let's talk"
                description="Open to senior full-stack and engineering-lead roles, and to project work. Tell me what you're building and I'll reply as soon as I can."
              />
              {/*
                The form does not depend on the profile fetch — it is rendered
                immediately, and only the email fallback line inside it needs data.
                Wrapping the whole form in Suspense would delay the primary action of
                the page behind a request it does not need.
              */}
              <Suspense fallback={<ContactForm />}>
                <FormWithEmail />
              </Suspense>
            </div>

            <Suspense fallback={<AsideSkeleton />}>
              <ContactAside />
            </Suspense>
          </div>
        </Container>
      </Section>
    </>
  );
}

async function FormWithEmail() {
  const profile = await getProfile();
  return <ContactForm email={setting(profile.settings, SETTINGS.contactEmail)} />;
}

async function ContactAside() {
  const profile = await getProfile();
  const { settings } = profile;

  const email = setting(settings, SETTINGS.contactEmail);
  const location = setting(settings, SETTINGS.contactLocation);
  const timezone = setting(settings, SETTINGS.contactTimezone);

  return (
    <aside className="flex flex-col gap-4">
      <Card className="flex flex-col gap-4 p-5">
        <h2 className="text-sm font-semibold text-foreground">Details</h2>

        <dl className="flex flex-col gap-3 text-sm">
          {email && (
            <div className="flex gap-2.5">
              <dt>
                <Mail aria-hidden className="mt-0.5 size-4 text-brand-fg" />
                <span className="sr-only">Email</span>
              </dt>
              <dd>
                <a
                  href={`mailto:${email}`}
                  className="rounded text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
                >
                  {email}
                </a>
              </dd>
            </div>
          )}

          {location && (
            <div className="flex gap-2.5">
              <dt>
                <MapPin aria-hidden className="mt-0.5 size-4 text-brand-fg" />
                <span className="sr-only">Location</span>
              </dt>
              <dd className="text-muted-foreground">{location}</dd>
            </div>
          )}

          {timezone && (
            <div className="flex gap-2.5">
              <dt>
                <Clock aria-hidden className="mt-0.5 size-4 text-brand-fg" />
                <span className="sr-only">Timezone</span>
              </dt>
              {/*
                Stated so a recruiter in another zone knows when to expect a reply
                rather than guessing. Rendered from the setting rather than computed
                from the visitor's clock — the useful fact is MY offset, not theirs.
              */}
              <dd className="text-muted-foreground">{timezone}</dd>
            </div>
          )}
        </dl>
      </Card>

      {profile.social_links.length > 0 && (
        <Card className="flex flex-col gap-3 p-5">
          <h2 className="text-sm font-semibold text-foreground">Elsewhere</h2>
          <SocialLinks links={profile.social_links} variant="list" />
        </Card>
      )}

      <Card className="flex flex-col gap-2 border-dashed p-5">
        <h2 className="text-sm font-semibold text-foreground">
          What happens to your message
        </h2>
        <p className="text-sm leading-relaxed text-muted-foreground">
          It is stored and emailed to me. Your IP address is hashed with a rotating salt
          for abuse control and never stored in the clear, and nothing here sets a
          tracking cookie.
        </p>
      </Card>
    </aside>
  );
}

function AsideSkeleton() {
  return (
    <div className="flex flex-col gap-4" aria-hidden>
      <Skeleton style={{ height: 180 }} className="w-full rounded-xl" />
      <Skeleton style={{ height: 160 }} className="w-full rounded-xl" />
    </div>
  );
}
