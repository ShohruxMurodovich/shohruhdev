// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { renderMarkdown } from "@/lib/content/markdown";
import { ArticleNotFoundError, renderMdxArticle } from "@/lib/content/mdx";

/**
 * Tests for the two content renderers.
 *
 * The blog has two content paths with deliberately different privileges:
 *
 *   renderMarkdown    — for bodies that arrived over the network. UNTRUSTED.
 *                       Sanitised, no JSX, no HTML string ever produced.
 *   renderMdxArticle  — for git-reviewed files. TRUSTED, compiles and executes JSX.
 *
 * The first group below is the security contract of the untrusted path. A change
 * that breaks it is a vulnerability, not a regression. The last group asserts the
 * property that keeps the two paths apart, which is that the trusted one cannot be
 * handed content from the untrusted side at all.
 */

async function md(source: string) {
  const { content } = await renderMarkdown(source);
  return renderToStaticMarkup(content);
}

describe("markdown security — the untrusted path", () => {
  it("renders a script tag as visible text, never as markup", async () => {
    const html = await md('<script>alert("xss")</script>');
    expect(html).not.toContain("<script");
    expect(html).toContain("&lt;script&gt;");
  });

  it("renders an img onerror payload as text", async () => {
    const html = await md('<img src=x onerror="alert(1)">');
    // The assertion is on the TAG. The escaped output legitimately contains the
    // characters ` onerror=` inside `&lt;img src=x onerror=...&gt;`, and that is
    // inert because the angle brackets are escaped, so the parser never sees an
    // element for the attribute to attach to.
    expect(html).not.toMatch(/<img[\s>]/);
    expect(html).toContain("&lt;img");
  });

  it("renders an iframe as text", async () => {
    const html = await md('<iframe src="https://evil.example"></iframe>');
    expect(html).not.toContain("<iframe");
    expect(html).toContain("&lt;iframe");
  });

  it("strips a javascript: link but keeps the label readable", async () => {
    const html = await md("[click me](javascript:alert(1))");
    expect(html).toContain("click me");
    expect(html).not.toContain("javascript:");
  });

  it("strips a data: URL link", async () => {
    const html = await md("[open](data:text/html;base64,PHNjcmlwdD4=)");
    expect(html).not.toContain("data:text/html");
  });

  it("strips a vbscript: link", async () => {
    const html = await md("[legacy](vbscript:msgbox)");
    expect(html).not.toContain("vbscript:");
  });

  it("allows http, https and mailto", async () => {
    for (const url of ["https://example.com/", "http://example.com/", "mailto:a@b.co"]) {
      expect(await md(`[link](${url})`)).toContain(`href="${url}"`);
    }
  });

  it("adds noopener noreferrer to external links only", async () => {
    const external = await md("[link](https://example.com/)");
    expect(external).toContain('rel="noopener noreferrer"');
    expect(external).toContain('target="_blank"');

    const internal = await md("[about](/about)");
    expect(internal).toContain('href="/about"');
    expect(internal).not.toContain('target="_blank"');
  });

  it("does not let a stored style attribute through", async () => {
    // The sanitiser drops the raw HTML entirely (it becomes text), so no style
    // attribute reaches the tree. This is what lets the schema forbid `style`
    // globally while Shiki — which runs after sanitising — still emits its own.
    const html = await md('<div style="position:fixed;inset:0;z-index:9999">x</div>');
    expect(html).not.toMatch(/<div[\s>]/);
    expect(html).not.toMatch(/\sstyle="position:fixed/);
  });

  it("strips an event handler on an allowed tag", async () => {
    // Markdown emphasis produces a real <em>; the raw span around it does not.
    const html = await md('<span onmouseover="alert(1)">*hi*</span>');
    expect(html).not.toMatch(/<span[^>]*onmouseover/);
  });
});

describe("markdown rendering", () => {
  it("renders headings with ids and reports them as a table of contents", async () => {
    const { content, toc } = await renderMarkdown(
      "## First section\n\nText.\n\n### A subsection\n\nMore.\n\n## Second section\n",
    );
    const html = renderToStaticMarkup(content);

    expect(toc).toEqual([
      { id: "first-section", text: "First section", depth: 2 },
      { id: "a-subsection", text: "A subsection", depth: 3 },
      { id: "second-section", text: "Second section", depth: 2 },
    ]);

    // Every entry must correspond to an id that exists in the output, or the
    // contents list is a set of links to nowhere.
    for (const entry of toc) {
      expect(html).toContain(`id="${entry.id}"`);
    }
  });

  it("excludes h1 and h4 from the table of contents", async () => {
    // h1 belongs to the page, and h4 is too deep to be navigation.
    const { toc } = await renderMarkdown("# Title\n\n## Kept\n\n#### Too deep\n");
    expect(toc.map((t) => t.text)).toEqual(["Kept"]);
  });

  it("highlights a fenced code block in a known language", async () => {
    const html = await md("```go\nfunc main() {}\n```");
    expect(html).toContain("shiki");
    // Both palettes are emitted so the theme toggle switches code with the page.
    expect(html).toContain("--shiki-light");
    expect(html).toContain("--shiki-dark");
  });

  it("renders an unknown language as plain text instead of throwing", async () => {
    const html = await md("```brainfuck\n+++++\n```");
    expect(html).toContain("+++++");
  });

  it("renders GFM tables inside a scrollable, labelled region", async () => {
    const html = await md("| a | b |\n| - | - |\n| 1 | 2 |");
    expect(html).toContain("<table");
    // The wrapper is what stops a wide table widening the whole document.
    expect(html).toContain("table-wrapper");
    expect(html).toContain('role="region"');
  });

  it("handles an empty source without throwing", async () => {
    expect(await md("")).toBe("");
    expect(await md("   \n\n  ")).toBe("");
  });

  it("renders the real seeded database post", async () => {
    // The one post on this site that travels the untrusted path. It contains
    // inline code with angle brackets, a fenced SQL block and a blockquote —
    // which is the combination most likely to expose a pipeline ordering bug.
    const source = [
      "MDX **compiles to JavaScript**.",
      "",
      "> MDX is compiled only from bytes read off the local filesystem.",
      "",
      "```sql",
      "CONSTRAINT blog_posts_mdx_requires_file_source CHECK (",
      "    format <> 'mdx' OR source = 'file'",
      ")",
      "```",
      "",
      "Someone can write `source='file', format='mdx', body='<script>…'`.",
    ].join("\n");

    const html = await md(source);
    expect(html).toContain("<strong>compiles to JavaScript</strong>");
    expect(html).toContain("<blockquote>");
    expect(html).toContain("shiki");
    // The angle brackets inside inline code stay escaped.
    expect(html).not.toContain("<script");
    expect(html).toContain("&lt;script&gt;");
  });
});

describe("mdx path — trusted, and reachable only by slug", () => {
  it("compiles a real article from the content directory", async () => {
    const { content, toc } = await renderMdxArticle("the-rate-limiter-that-never-ran");
    const html = renderToStaticMarkup(content);

    expect(html).toContain("shiki");
    expect(toc.length).toBeGreaterThan(2);
    // The frontmatter must be stripped, not rendered as a paragraph of YAML.
    expect(html).not.toContain("publishedAt");
    // <Callout> is JSX — proof that the trusted path really does evaluate it,
    // and the reason this path is restricted to reviewed files.
    expect(html).toContain("Note");
  });

  it("rejects a path traversal attempt", async () => {
    // The slug reaching this function comes from the database by way of an API
    // response. A row whose slug read `../../../etc/passwd` would otherwise turn
    // an article route into an arbitrary-file-read endpoint.
    for (const slug of [
      "../../../etc/passwd",
      "../../package",
      "..%2F..%2Fpackage",
      "foo/../../bar",
      "/etc/passwd",
      "a.b",
      "UPPERCASE",
      "with space",
      "",
    ]) {
      await expect(renderMdxArticle(slug)).rejects.toBeInstanceOf(ArticleNotFoundError);
    }
  });

  it("reports a missing article as not-found rather than crashing", async () => {
    // The normal state for a post whose row outlived its file. The page has to
    // survive the gap until the sync command archives the row.
    await expect(renderMdxArticle("no-such-article")).rejects.toBeInstanceOf(
      ArticleNotFoundError,
    );
  });

  it("exposes no function that accepts MDX as a string", async () => {
    // THE structural property of the split. If a future refactor adds a
    // `renderMdxString(source)` for convenience, this fails — which is the point.
    // A rule in a comment survives until someone is in a hurry; a missing
    // parameter is a type error, and this is the test that keeps it missing.
    const mdxModule = await import("@/lib/content/mdx");
    const exported = Object.entries(mdxModule).filter(
      ([, value]) => typeof value === "function",
    );

    expect(exported.map(([name]) => name).sort()).toEqual([
      "ArticleNotFoundError",
      "renderMdxArticle",
    ]);
    // renderMdxArticle takes exactly one parameter, the slug. A second one is
    // how "just pass the body through" gets added.
    expect(mdxModule.renderMdxArticle.length).toBe(1);
  });
});
