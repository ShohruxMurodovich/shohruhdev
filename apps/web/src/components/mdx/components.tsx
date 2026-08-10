import type { ComponentPropsWithoutRef, ReactNode } from "react";
import { AlertTriangle, Info, Lightbulb, TriangleAlert } from "lucide-react";
import { CodeBlock } from "@/components/mdx/code-block";
import { cn } from "@/lib/utils";

/**
 * The component maps handed to the two content renderers.
 *
 * TWO MAPS, AND THE DIFFERENCE MATTERS.
 *
 *   proseComponents — given to the sanitised Markdown renderer. Element
 *                     overrides only. Nothing here can be summoned by name from
 *                     the source, because Markdown has no syntax for that.
 *
 *   mdxComponents   — proseComponents plus the components an ARTICLE may invoke
 *                     as JSX: <Callout>, <Figure>. Available only to file-sourced
 *                     MDX, which is git-reviewed.
 *
 * A component added to the wrong map becomes reachable from database content. The
 * split is the reason there are two exports rather than one with a flag.
 *
 * Typography lives in styles/prose.css; these components exist for BEHAVIOUR —
 * a copy button, a scroll container, a semantic wrapper — not for a className.
 */

// ---------------------------------------------------------------------------
// element overrides, shared by both paths
// ---------------------------------------------------------------------------

/**
 * Tables get a scrolling wrapper.
 *
 * Without it a five-column table is wider than a phone and widens the whole
 * document, producing horizontal scroll on the body — which breaks the layout of
 * every other element on the page, not just the table.
 *
 * `tabIndex` and `role="region"` make the scroll container keyboard-operable, as
 * WCAG 2.1.1 requires of any scrollable area; the label tells a screen-reader user
 * what they have landed in.
 */
function Table(props: ComponentPropsWithoutRef<"table">) {
  return (
    <div
      className="table-wrapper"
      tabIndex={0}
      role="region"
      aria-label="Table, scrollable"
    >
      <table {...props} />
    </div>
  );
}

/**
 * Images render as a plain `<img>`, not `next/image`.
 *
 * next/image needs intrinsic dimensions and a configured remote pattern for every
 * host. Article images come from a Markdown source that carries neither, and
 * guessing dimensions is what produces layout shift rather than preventing it.
 * `loading="lazy"` and `decoding="async"` are the parts of the optimisation that
 * do not require knowing the size.
 */
function Image({ alt, ...props }: ComponentPropsWithoutRef<"img">) {
  return (
    // eslint-disable-next-line @next/next/no-img-element -- see the comment above
    <img
      // Never undefined. An image with no alt attribute is announced by its
      // filename; an empty one marks it decorative, which is the right default
      // for a picture whose author did not describe it.
      alt={alt ?? ""}
      loading="lazy"
      decoding="async"
      {...props}
    />
  );
}

/**
 * Headings render an anchor link beside them.
 *
 * The id comes from rehype-slug, which has already run — this only adds the
 * affordance for copying a link to a section.
 */
function heading(Tag: "h2" | "h3") {
  function Heading({ id, children, ...props }: ComponentPropsWithoutRef<"h2">) {
    if (!id) return <Tag {...props}>{children}</Tag>;

    return (
      <Tag id={id} {...props}>
        <a
          href={`#${id}`}
          className={cn(
            "group/anchor no-underline",
            // The link wraps the heading text, so the whole heading is the target
            // rather than a 16px "#" that fails WCAG 2.5.8 on its own.
            "inline-flex items-baseline gap-2",
          )}
        >
          {children}
          <span
            aria-hidden
            className="text-subtle-foreground opacity-0 transition-opacity dur-fast group-hover/anchor:opacity-100 group-focus-visible/anchor:opacity-100"
          >
            #
          </span>
          {/* The visible text already names the section; this tells a screen
              reader what activating the link does. */}
          <span className="sr-only">(permalink)</span>
        </a>
      </Tag>
    );
  }
  Heading.displayName = `Heading${Tag}`;
  return Heading;
}

/** Shared element overrides. */
export const proseComponents = {
  pre: CodeBlock,
  table: Table,
  img: Image,
  h2: heading("h2"),
  h3: heading("h3"),
} as const;

// ---------------------------------------------------------------------------
// MDX-only components
// ---------------------------------------------------------------------------

const calloutVariants = {
  note: {
    icon: Info,
    label: "Note",
    // Border and text use the *-text tokens, which are the measured
    // foreground-safe values. The *-fill tokens are for solid backgrounds with
    // white on top and would fail as text here.
    className: "border-info-text/40 bg-info-text/5",
    iconClassName: "text-info-text",
  },
  tip: {
    icon: Lightbulb,
    label: "Tip",
    className: "border-success-text/40 bg-success-text/5",
    iconClassName: "text-success-text",
  },
  warning: {
    icon: AlertTriangle,
    label: "Warning",
    className: "border-warning-text/40 bg-warning-text/5",
    iconClassName: "text-warning-text",
  },
  danger: {
    icon: TriangleAlert,
    label: "Careful",
    className: "border-danger-text/40 bg-danger-text/5",
    iconClassName: "text-danger-text",
  },
} as const;

export type CalloutType = keyof typeof calloutVariants;

/**
 * An aside within an article.
 *
 * Colour is not the only signal. Each variant carries an icon AND a visible text
 * label, so the distinction between a tip and a warning survives greyscale
 * printing, a monochrome display, and every form of colour blindness — which is
 * WCAG 1.4.1, and the reason a bare coloured left border is not enough.
 */
export function Callout({
  type = "note",
  title,
  children,
}: {
  type?: CalloutType;
  title?: string;
  children: ReactNode;
}) {
  const variant = calloutVariants[type] ?? calloutVariants.note;
  const Icon = variant.icon;

  return (
    <aside
      className={cn(
        "my-6 rounded-lg border-l-4 border-y border-r border-border px-4 py-3",
        variant.className,
      )}
    >
      <p
        className={cn(
          "mb-1 flex items-center gap-2 text-sm font-semibold",
          variant.iconClassName,
        )}
      >
        <Icon className="size-4 shrink-0" aria-hidden />
        {title ?? variant.label}
      </p>
      <div className="text-muted-foreground [&>*+*]:mt-2">{children}</div>
    </aside>
  );
}

/** An image with a caption, as a proper figure/figcaption pair. */
export function Figure({
  src,
  alt,
  caption,
}: {
  src: string;
  alt: string;
  caption?: string;
}) {
  return (
    <figure className="my-6">
      <Image src={src} alt={alt} />
      {caption ? <figcaption>{caption}</figcaption> : null}
    </figure>
  );
}

/**
 * What a file-sourced MDX article may reach.
 *
 * An article can only use what is in this object: `evaluate` gives the compiled
 * module no access to this module's scope, so `<SomethingElse>` resolves to an
 * unknown element rather than to a binding that happens to be in scope.
 */
export const mdxComponents = {
  ...proseComponents,
  Callout,
  Figure,
} as const;
