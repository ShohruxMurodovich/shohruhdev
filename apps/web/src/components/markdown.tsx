import * as React from "react";

/**
 * A deliberately minimal Markdown renderer for database-authored content.
 *
 * WHY NOT A LIBRARY
 *
 * The obvious move is `react-markdown` or `next-mdx-remote`. Both are wrong here, for
 * different reasons:
 *
 *   - MDX compiles to JavaScript. Rendering MDX that came out of a database is remote
 *     code execution: anything that can write a row can execute code in every
 *     visitor's browser. The API enforces this with a CHECK constraint
 *     (`format <> 'mdx' OR source = 'file'`) precisely so this cannot happen by
 *     accident, and the file-based MDX pipeline in Phase 3 is for git-reviewed posts
 *     only.
 *   - A general Markdown renderer accepts raw HTML by default and needs a sanitiser
 *     chain bolted on to be safe. That is a real dependency, a real bundle cost, and
 *     a configuration that is easy to get subtly wrong.
 *
 * WHAT THIS DOES INSTEAD
 *
 * It produces React elements from a fixed grammar — paragraphs, bold, italic, inline
 * code, links, and lists — and nothing else. Raw HTML in the source is never parsed;
 * it renders as literal text, because every value ends up as a React text child and
 * React escapes those. There is no `dangerouslySetInnerHTML` anywhere in this file,
 * which is what makes the safety property hold by construction rather than by
 * configuration.
 *
 * The grammar covers exactly what the case-study fields use. Anything richer belongs
 * in a git-reviewed MDX file, which is the Phase 3 blog pipeline.
 */

export function Markdown({ source }: { source: string }) {
  return <>{renderBlocks(source)}</>;
}

/** Split on blank lines into paragraphs and lists. */
function renderBlocks(source: string): React.ReactNode[] {
  const blocks = source
    .replace(/\r\n/g, "\n")
    .split(/\n{2,}/)
    .map((block) => block.trim())
    .filter(Boolean);

  return blocks.map((block, index) => {
    const lines = block.split("\n");

    // An unordered list: every line starts with a bullet marker.
    if (lines.every((line) => /^[-*]\s+/.test(line))) {
      return (
        <ul key={index}>
          {lines.map((line, itemIndex) => (
            <li key={itemIndex}>{renderInline(line.replace(/^[-*]\s+/, ""))}</li>
          ))}
        </ul>
      );
    }

    // An ordered list.
    if (lines.every((line) => /^\d+[.)]\s+/.test(line))) {
      return (
        <ol key={index}>
          {lines.map((line, itemIndex) => (
            <li key={itemIndex}>{renderInline(line.replace(/^\d+[.)]\s+/, ""))}</li>
          ))}
        </ol>
      );
    }

    // A heading. Only h3 and h4 are produced: these blocks are rendered under an h2
    // the page already owns, and jumping to h1 would break the document outline.
    const heading = /^(#{3,4})\s+(.*)$/.exec(block);
    if (heading) {
      const Tag = heading[1].length === 3 ? "h3" : "h4";
      return <Tag key={index}>{renderInline(heading[2])}</Tag>;
    }

    // A paragraph. Single newlines inside it become spaces rather than <br>, matching
    // Markdown's own soft-wrap behaviour — the source is hard-wrapped for
    // readability, and honouring those wraps would produce ragged output.
    return <p key={index}>{renderInline(lines.join(" "))}</p>;
  });
}

/**
 * Inline formatting: `**bold**`, `*italic*`, `` `code` ``, `[text](url)`.
 *
 * One regex with alternation and a single pass, so the markers cannot nest in a way
 * that produces unbalanced output. Everything not matched is emitted as a text node,
 * which React escapes.
 */
const inlinePattern = /(\*\*[^*]+\*\*)|(\*[^*]+\*)|(`[^`]+`)|(\[[^\]]+\]\([^)\s]+\))/g;

function renderInline(text: string): React.ReactNode[] {
  const nodes: React.ReactNode[] = [];
  let lastIndex = 0;
  let key = 0;

  for (const match of text.matchAll(inlinePattern)) {
    const token = match[0];
    const start = match.index;

    if (start > lastIndex) {
      nodes.push(text.slice(lastIndex, start));
    }

    if (token.startsWith("**")) {
      nodes.push(<strong key={key++}>{token.slice(2, -2)}</strong>);
    } else if (token.startsWith("`")) {
      nodes.push(<code key={key++}>{token.slice(1, -1)}</code>);
    } else if (token.startsWith("[")) {
      const link = /^\[([^\]]+)\]\(([^)\s]+)\)$/.exec(token);
      if (link) {
        nodes.push(renderLink(link[1], link[2], key++));
      } else {
        nodes.push(token);
      }
    } else {
      nodes.push(<em key={key++}>{token.slice(1, -1)}</em>);
    }

    lastIndex = start + token.length;
  }

  if (lastIndex < text.length) {
    nodes.push(text.slice(lastIndex));
  }
  return nodes;
}

/**
 * A link, with the scheme checked.
 *
 * This is the one place unvalidated content could still become executable:
 * `[click](javascript:alert(1))` in an href runs on click. React does warn about
 * javascript: URLs in newer versions, but relying on a framework warning for a
 * security property is not a control. An allowlist of schemes is.
 *
 * A rejected URL renders as plain text rather than being silently dropped, so the
 * content is still readable and the problem is visible to whoever wrote it.
 */
const allowedSchemes = ["http:", "https:", "mailto:"];

function renderLink(label: string, href: string, key: number): React.ReactNode {
  // Relative and anchor links are fine and have no scheme to check.
  const isRelative = href.startsWith("/") || href.startsWith("#");

  if (!isRelative) {
    let scheme: string;
    try {
      scheme = new URL(href).protocol;
    } catch {
      // Unparseable — render the source text, unlinked.
      return <React.Fragment key={key}>{`[${label}](${href})`}</React.Fragment>;
    }
    if (!allowedSchemes.includes(scheme)) {
      return <React.Fragment key={key}>{label}</React.Fragment>;
    }
  }

  const external = href.startsWith("http");

  return (
    <a
      key={key}
      href={href}
      {...(external ? { target: "_blank", rel: "noopener noreferrer" } : {})}
    >
      {label}
      {external && <span className="sr-only"> (opens in a new tab)</span>}
    </a>
  );
}
