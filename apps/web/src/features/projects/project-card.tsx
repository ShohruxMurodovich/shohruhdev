import Link from "next/link";
import Image from "next/image";
import { ArrowUpRight, Globe } from "lucide-react";
import { GithubIcon } from "@/components/icons/brands";
import { Badge, Card } from "@/components/ui";
import { cn, formatPeriod } from "@/lib/utils";
import { brandGradient } from "@/features/projects/gradient";
import type { ProjectCard as ProjectCardData } from "@/lib/schemas";

/** How many technologies a card shows before collapsing the rest into a count. */
const visibleTech = 4;

/**
 * One project card.
 *
 * The whole card is the link target, implemented with a stretched pseudo-element on
 * the title anchor rather than by wrapping the card in an `<a>`. Wrapping would nest
 * the repository and demo links inside the card link — invalid HTML, and browsers
 * resolve it by discarding the inner anchors, so the demo link silently stops working.
 */
export function ProjectCard({
  project,
  priority = false,
}: {
  project: ProjectCardData;
  priority?: boolean;
}) {
  const period = project.started_at
    ? formatPeriod(project.started_at, project.ended_at)
    : null;

  return (
    <Card
      as="article"
      interactive
      // `isolate` creates a containing block for the stretched link, so its absolute
      // positioning is bounded by this card rather than the nearest positioned
      // ancestor further up the tree.
      className="group relative isolate flex flex-col overflow-hidden"
    >
      <div className="relative aspect-[16/9] w-full overflow-hidden border-b border-border">
        {project.cover_image ? (
          <Image
            src={project.cover_image.url}
            alt={project.cover_image.alt}
            fill
            // Tells the optimiser the rendered width at each breakpoint. Without it
            // Next assumes 100vw and serves a desktop-width image to a phone, which
            // is usually the single largest waste on a card grid.
            sizes="(min-width: 1024px) 33vw, (min-width: 640px) 50vw, 100vw"
            className="object-cover transition-transform duration-300 group-hover:scale-[1.02]"
            priority={priority}
            {...(project.cover_image.blur_data_url
              ? {
                  placeholder: "blur" as const,
                  blurDataURL: project.cover_image.blur_data_url,
                }
              : {})}
          />
        ) : (
          /**
           * A generated gradient rather than a stock placeholder image.
           *
           * Several of these systems are internal — a fuel-card CRM and an employee
           * evaluation module have no public screenshot to show, and that is normal
           * rather than a gap to paper over. The gradient is derived from the slug,
           * so each project gets a stable, distinct identity and the grid reads as
           * designed instead of unfinished.
           */
          <div
            aria-hidden
            className="absolute inset-0"
            style={{ background: brandGradient(project.slug) }}
          >
            <span className="absolute inset-0 grid place-items-center font-mono text-5xl font-bold text-brand-foreground/25">
              {initials(project.title)}
            </span>
          </div>
        )}

        {project.featured && (
          <Badge
            variant="brand"
            size="sm"
            // z-10 keeps it above the stretched link's ::after, or the badge would be
            // covered and the card's hover target would sit on top of it.
            className="absolute left-3 top-3 z-10 backdrop-blur-sm"
          >
            Featured
          </Badge>
        )}
      </div>

      <div className="flex flex-1 flex-col gap-3 p-5">
        <div className="flex items-start justify-between gap-3">
          <h3 className="text-base font-semibold leading-snug text-foreground">
            <Link
              href={`/projects/${project.slug}`}
              // The stretched link. after:absolute after:inset-0 makes the entire
              // card clickable while the anchor's accessible name stays the title.
              className="after:absolute after:inset-0 after:content-[''] outline-none focus-visible:underline"
            >
              {project.title}
            </Link>
          </h3>
          <ArrowUpRight
            aria-hidden
            className="mt-0.5 size-4 shrink-0 text-subtle-foreground transition-transform duration-200 group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-brand-fg"
          />
        </div>

        {(project.company || period) && (
          <p className="text-xs text-subtle-foreground">
            {project.company}
            {project.company && period ? " · " : ""}
            {period}
          </p>
        )}

        <p className="line-clamp-3 text-sm leading-relaxed text-muted-foreground">
          {project.summary}
        </p>

        {project.metrics.length > 0 && (
          <dl className="mt-1 grid grid-cols-2 gap-2">
            {project.metrics.slice(0, 2).map((metric) => (
              <div key={metric.label} className="rounded-lg bg-inset px-3 py-2">
                {/*
                  tabular-nums so a column of figures aligns on the digits. Without
                  it, proportional numerals make "10,000+" and "−70%" sit at
                  different visual widths and the grid looks misaligned.
                */}
                <dd className="font-mono text-sm font-semibold tabular-nums text-brand-fg">
                  {metric.value}
                </dd>
                <dt className="mt-0.5 line-clamp-1 text-2xs text-subtle-foreground">
                  {metric.label}
                </dt>
              </div>
            ))}
          </dl>
        )}

        <div className="mt-auto flex flex-wrap items-center gap-1.5 pt-2">
          {project.tech_stack.slice(0, visibleTech).map((tech) => (
            <Badge key={tech} variant="outline" size="sm">
              {tech}
            </Badge>
          ))}
          {project.tech_stack.length > visibleTech && (
            <span className="text-2xs text-subtle-foreground">
              +{project.tech_stack.length - visibleTech}
            </span>
          )}
        </div>

        {(project.repo_url || project.live_url) && (
          <div className="flex items-center gap-3 border-t border-border pt-3">
            {project.repo_url && (
              <ExternalLink href={project.repo_url} icon={GithubIcon} label="Code" />
            )}
            {project.live_url && (
              <ExternalLink href={project.live_url} icon={Globe} label="Live" />
            )}
          </div>
        )}
      </div>
    </Card>
  );
}

/**
 * A link that must sit above the stretched card link.
 *
 * `relative z-10` is what makes it clickable at all: the card's ::after covers the
 * whole surface, so anything meant to remain independently clickable has to be
 * raised above it.
 */
function ExternalLink({
  href,
  icon: Icon,
  label,
}: {
  href: string;
  /**
   * React.ComponentType, not a bare function signature. lucide icons are
   * ForwardRefExoticComponent, whose return type is ReactNode rather than
   * ReactElement — so `(props) => ReactElement` rejects them while accepting the
   * local brand SVGs, which is exactly backwards.
   */
  icon: React.ComponentType<{ className?: string }>;
  label: string;
}) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className={cn(
        "relative z-10 inline-flex items-center gap-1.5 rounded text-xs",
        "text-subtle-foreground outline-none transition-colors",
        "hover:text-brand-fg focus-visible:ring-2 focus-visible:ring-ring",
      )}
    >
      <Icon className="size-3.5" />
      {label}
      <span className="sr-only">(opens in a new tab)</span>
    </a>
  );
}

/** Up to two initials from a title, for the gradient placeholder. */
function initials(title: string): string {
  return title
    .split(/[\s—–-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((word) => word[0]?.toUpperCase() ?? "")
    .join("");
}
