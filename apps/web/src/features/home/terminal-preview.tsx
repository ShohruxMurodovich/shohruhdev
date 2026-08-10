import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { Container, Section } from "@/components/ui";
import type { Profile, Stats } from "@/lib/schemas";

/**
 * A static preview of the interactive terminal at /terminal.
 *
 * A rendered transcript: entirely static HTML, zero JavaScript. The real thing —
 * command registry, history, Tab completion, a `role="log"` scrollback — lives on
 * its own page.
 *
 * That split is deliberate. A landing page should not pay for an interactive terminal
 * that most visitors will scroll past, and a fake terminal that looks interactive but
 * ignores clicks is worse than one that visibly is not. This is presented as output,
 * not as an input you can type into.
 *
 * The values are real — pulled from the same profile and stats the rest of the page
 * uses — so the preview cannot drift from the content it advertises.
 */
export function TerminalPreview({ profile, stats }: { profile: Profile; stats: Stats }) {
  const currentRole = profile.experiences.find((role) => role.current);
  const featuredSkills = profile.skill_groups
    .flatMap((group) => group.skills)
    .filter((skill) => skill.featured)
    .slice(0, 8)
    .map((skill) => skill.name);

  return (
    <Section spacing="tight" labelledBy="terminal-heading">
      <Container size="narrow">
        <h2 id="terminal-heading" className="sr-only">
          Terminal preview
        </h2>

        <div className="overflow-hidden rounded-xl border border-border bg-inset shadow-lg">
          {/* Window chrome */}
          <div className="flex items-center gap-2 border-b border-border bg-card px-4 py-2.5">
            <span aria-hidden className="flex gap-1.5">
              <span className="size-2.5 rounded-full bg-danger/70" />
              <span className="size-2.5 rounded-full bg-warning/70" />
              <span className="size-2.5 rounded-full bg-success/70" />
            </span>
            <p className="flex-1 text-center font-mono text-xs text-subtle-foreground">
              shohruhdev.uz — zsh
            </p>
          </div>

          {/*
            A <pre> containing the whole transcript.
            One element rather than a div per line, so a screen reader reads it as the
            block of preformatted output it is — and so copying it copies the text
            rather than a soup of nested spans.
          */}
          <pre className="scroll-x overflow-x-auto p-4 font-mono text-xs leading-relaxed sm:p-5 sm:text-sm">
            <code>
              <Line command="whoami" />
              <Output>Shohrux Abdullaev</Output>
              <Output className="text-subtle-foreground">
                {currentRole
                  ? `${currentRole.title} @ ${currentRole.company}`
                  : "Full-stack engineer"}
              </Output>
              {"\n"}
              <Line command="cat experience.txt" />
              <Output>
                {Math.floor(stats.years_experience)}+ years · {stats.company_count}{" "}
                companies · {stats.project_count} systems shipped
              </Output>
              <Output className="text-subtle-foreground">
                Frontend Developer → Engineering Team Lead
              </Output>
              {"\n"}
              <Line command="skills --featured" />
              <Output>{featuredSkills.join("  ")}</Output>
              {"\n"}
              <Line command="help" />
              <Output className="text-subtle-foreground">
                21 commands. ls, cd, cat, neofetch — and cd actually navigates.
              </Output>
            </code>
          </pre>
        </div>

        <p className="mt-4 text-sm">
          <Link
            href="/terminal"
            className="group inline-flex min-h-6 items-center gap-1.5 rounded font-medium text-brand-fg outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
          >
            Open the real one
            <ArrowRight
              aria-hidden
              className="size-4 transition-transform dur-fast group-hover:translate-x-0.5"
            />
          </Link>
        </p>
      </Container>
    </Section>
  );
}

/**
 * A prompt line.
 *
 * The `$` is aria-hidden: a screen reader announcing "dollar" before every command is
 * noise, and the command itself is what carries the meaning.
 */
function Line({ command }: { command: string }) {
  return (
    <span className="block">
      <span aria-hidden className="text-brand-fg">
        $&nbsp;
      </span>
      <span className="text-foreground">{command}</span>
    </span>
  );
}

function Output({
  children,
  className,
}: {
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <span className={`block text-muted-foreground ${className ?? ""}`}>{children}</span>
  );
}
