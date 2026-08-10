import type { Metadata } from "next";
import Link from "next/link";
import { ArrowUpRight, ShieldCheck } from "lucide-react";
import { Card, Container, Section, SectionHeading } from "@/components/ui";
import { Reveal } from "@/components/motion/reveal";
import { toolGroups, tools } from "@/features/playground/registry";
import { itemListJsonLd, JsonLd } from "@/lib/seo/jsonld";
import { siteUrl } from "@/lib/env";

export const metadata: Metadata = {
  title: "Playground",
  description:
    "Thirteen developer utilities that run entirely in your browser — JSON, JWT, Base64, UUID, regex, cron, SQL, colour, hashes, timestamps and QR. Nothing you type is transmitted.",
  alternates: { canonical: "/playground" },
};

/**
 * The playground index.
 *
 * A Server Component that renders from the registry's METADATA only — it never
 * touches a tool's implementation, so this page's bundle contains no tool code.
 * Each card is a plain link; the implementation loads when its route does.
 */
export default function PlaygroundPage() {
  return (
    <Section labelledBy="playground-heading">
      <Container>
        <div className="flex flex-col gap-10">
          <SectionHeading
            id="playground-heading"
            as="h1"
            eyebrow="Playground"
            title="Small tools that do one thing"
            description="The utilities I kept opening a random ad-covered site for. Every one of them runs entirely in your browser."
          />

          <JsonLd
            data={itemListJsonLd(
              tools.map((tool) => ({
                name: tool.name,
                url: `${siteUrl}/playground/${tool.slug}`,
                description: tool.tagline,
              })),
            )}
          />

          <PrivacyNote />

          {toolGroups.map((group) => {
            const groupTools = tools.filter((tool) => tool.group === group.id);
            if (groupTools.length === 0) return null;

            return (
              <section key={group.id} aria-labelledby={`group-${group.id}`}>
                <h2
                  id={`group-${group.id}`}
                  className="mb-4 text-xs font-semibold uppercase tracking-wider text-subtle-foreground"
                >
                  {group.name}
                </h2>

                <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                  {groupTools.map((tool, index) => (
                    <Reveal
                      as="li"
                      key={tool.slug}
                      delay={Math.min(index, 4) * 50}
                      className="flex"
                    >
                      <Card className="group relative flex w-full flex-col gap-2 p-5 transition-colors dur-fast hover:bg-card-hover">
                        <div className="flex items-center gap-2.5">
                          <tool.icon
                            className="size-4 shrink-0 text-brand-fg"
                            aria-hidden
                          />
                          <h3 className="text-sm font-semibold text-foreground">
                            {/*
                              The whole card is the target via `after:inset-0`,
                              rather than a small text link — easier to hit, and
                              one tab stop per tool instead of two.
                            */}
                            <Link
                              href={`/playground/${tool.slug}`}
                              className="outline-none after:absolute after:inset-0 after:rounded-xl group-focus-within:after:ring-2 group-focus-within:after:ring-ring"
                            >
                              {tool.name}
                            </Link>
                          </h3>
                          <ArrowUpRight
                            aria-hidden
                            className="ml-auto size-4 shrink-0 text-subtle-foreground transition-transform dur-fast group-hover:-translate-y-0.5 group-hover:translate-x-0.5"
                          />
                        </div>
                        <p className="text-pretty text-sm leading-relaxed text-muted-foreground">
                          {tool.tagline}
                        </p>
                      </Card>
                    </Reveal>
                  ))}
                </ul>
              </section>
            );
          })}
        </div>
      </Container>
    </Section>
  );
}

/**
 * The privacy claim, stated once and precisely.
 *
 * Worth its own block because "runs in your browser" is what every one of these
 * sites claims while posting your JWT to an analytics endpoint. The specific,
 * checkable version of the claim is more persuasive than the adjective — and the
 * test suite asserts it rather than the copy.
 */
function PrivacyNote() {
  return (
    <div className="flex items-start gap-3 rounded-xl border border-brand-border bg-brand-subtle px-4 py-3">
      <ShieldCheck className="mt-0.5 size-5 shrink-0 text-brand-fg" aria-hidden />
      <p className="text-pretty text-sm leading-relaxed text-muted-foreground">
        <span className="font-medium text-foreground">
          Nothing you type here is transmitted.
        </span>{" "}
        Every tool is loaded with <code className="font-mono text-xs">ssr: false</code>{" "}
        and runs only in your browser — there is no server-side code path that could see
        the input. The JWT decoder never asks for a signing key, and a test in the
        repository fails the build if any tool gains a network call.
      </p>
    </div>
  );
}
