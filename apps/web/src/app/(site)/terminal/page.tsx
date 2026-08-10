import type { Metadata } from "next";
import { Container, Section, SectionHeading } from "@/components/ui";
import { Terminal } from "@/features/terminal/terminal";
import type { SiteContent } from "@/features/terminal/content";
import { tools } from "@/features/playground/registry";
import { getLatestPosts, getProfile, getProjects, getStats } from "@/lib/api/queries";

export const metadata: Metadata = {
  title: "Terminal",
  description:
    "A working shell over this site's content. ls, cd, cat, neofetch — with history, Tab completion, and a Tab key that is not a keyboard trap.",
  alternates: { canonical: "/terminal" },
};

export default function TerminalPage() {
  return (
    <Section labelledBy="terminal-heading">
      <Container size="narrow">
        <div className="flex flex-col gap-8">
          <SectionHeading
            id="terminal-heading"
            as="h1"
            eyebrow="Terminal"
            title="An actual shell, not a gimmick"
            description="Every command reads the same data the rest of the site does, and cd genuinely navigates. Type help to start."
          />

          {/*
            The content snapshot is assembled here, in one `use cache` boundary,
            and handed down as a prop. See features/terminal/content.ts for why
            the terminal takes a snapshot rather than fetching per command: a
            shell that shows a spinner is not a shell.
          */}
          <TerminalWithContent />
        </div>
      </Container>
    </Section>
  );
}

/**
 * Assembles the snapshot.
 *
 * `use cache` for the same reason as the article renderer: without it the four
 * reads are uncached data in a page body, which Cache Components refuses to
 * prerender. With it, the whole snapshot is part of the build output and the
 * terminal is interactive the moment the JavaScript lands.
 */
async function TerminalWithContent() {
  "use cache";

  // Concurrently: four independent reads, and awaiting them in sequence would
  // make the page take as long as all four.
  const [profile, stats, projects, posts] = await Promise.all([
    getProfile(),
    getStats(),
    getProjects({ page: 1, perPage: 50 }),
    getLatestPosts(20),
  ]);

  const content: SiteContent = {
    profile,
    stats,
    projects: projects.items,
    posts,
    // Only the three fields a listing needs. Passing the whole registry would
    // drag every tool's icon component into the client payload.
    tools: tools.map((tool) => ({
      slug: tool.slug,
      name: tool.name,
      tagline: tool.tagline,
    })),
    /**
     * The render time, captured inside the cache scope.
     *
     * Reading the clock in a Server Component that has not first read uncached or
     * request data is a build error under Cache Components (`next-prerender-
     * current-time`) — and correctly so, since a prerendered page would freeze
     * whatever moment the build ran at. Inside a `use cache` scope the value is
     * part of an entry with a known lifetime and refreshes with it, which is the
     * same arrangement the footer's copyright year uses.
     */
    builtAt: new Date().toISOString().replace(".000", ""),
  };

  return <Terminal content={content} />;
}
