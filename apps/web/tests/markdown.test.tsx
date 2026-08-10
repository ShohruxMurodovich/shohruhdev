// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { Markdown } from "@/components/markdown";

/**
 * Tests for the Markdown renderer.
 *
 * This component is a SECURITY BOUNDARY, not a formatting convenience. Its input is
 * database-authored — a project's case-study body, editable from the admin panel — so
 * anything it fails to neutralise executes in every visitor's browser.
 *
 * The first group is the security contract. The second is the grammar it supports.
 * A change that breaks the first group is a vulnerability, not a regression.
 */

function render(source: string) {
  return renderToStaticMarkup(<Markdown source={source} />);
}

describe("Markdown security", () => {
  it("renders raw HTML as visible text, never as markup", () => {
    const html = render('<script>alert("xss")</script>');
    // The tag must be escaped into text. If this ever contains a literal
    // `<script>`, the renderer has started emitting unsanitised HTML.
    expect(html).not.toContain("<script>");
    expect(html).toContain("&lt;script&gt;");
  });

  it("escapes an img onerror payload", () => {
    const html = render('<img src=x onerror="alert(1)">');
    expect(html).not.toContain("<img");
    expect(html).toContain("&lt;img");
  });

  it("cannot emit an event handler attribute, because the tag itself is escaped", () => {
    const html = render('Click <div onclick="steal()">here</div>');

    // The assertion is on the TAG, not on the string "onclick".
    //
    // The escaped output legitimately contains the characters ` onclick=` inside
    // `&lt;div onclick=&quot;steal()&quot;&gt;` — and that is inert, because the
    // angle brackets are escaped so the parser never sees an element for the
    // attribute to attach to. An earlier version of this test asserted
    // `not.toMatch(/\sonclick=/)` and failed on correct output, which would have
    // been a false alarm about a vulnerability that does not exist.
    expect(html).not.toMatch(/<div[\s>]/);
    expect(html).toContain("&lt;div");
    // The quotes are escaped too, so the attribute value cannot terminate anything.
    expect(html).toContain("&quot;");
  });

  it("strips a javascript: link, keeping the label as plain text", () => {
    const html = render("[click me](javascript:alert(1))");
    // The label survives so the content stays readable; the href does not.
    expect(html).toContain("click me");
    expect(html).not.toContain("javascript:");
    expect(html).not.toContain("<a");
  });

  it("strips a data: URL link", () => {
    const html = render("[open](data:text/html,<script>alert(1)</script>)");
    expect(html).not.toContain("data:text/html");
    expect(html).not.toContain("<a");
  });

  it("allows http, https and mailto links", () => {
    for (const url of [
      "https://example.com",
      "http://example.com",
      "mailto:someone@example.com",
    ]) {
      const html = render(`[link](${url})`);
      expect(html).toContain(`href="${url}"`);
    }
  });

  it("adds noopener noreferrer to external links", () => {
    const html = render("[link](https://example.com)");
    expect(html).toContain('rel="noopener noreferrer"');
    expect(html).toContain('target="_blank"');
  });

  it("does not add target=_blank to internal links", () => {
    const html = render("[about](/about)");
    expect(html).toContain('href="/about"');
    expect(html).not.toContain('target="_blank"');
  });

  it("renders an unparseable link as its literal source text", () => {
    const html = render("[label](ht!tp://%%%)");
    // Neither a link nor silently dropped — the author needs to see the problem.
    expect(html).not.toContain("<a");
    expect(html).toContain("label");
  });
});

describe("Markdown grammar", () => {
  it("splits blank-line-separated blocks into paragraphs", () => {
    const html = render("First paragraph.\n\nSecond paragraph.");
    expect(html.match(/<p>/g)).toHaveLength(2);
  });

  it("joins single newlines within a paragraph rather than breaking the line", () => {
    // Markdown soft-wrap: the source is hard-wrapped for readability, and honouring
    // those wraps would produce ragged output.
    const html = render("one\ntwo");
    expect(html).toContain("one two");
    expect(html).not.toContain("<br");
  });

  it("renders bold, italic and inline code", () => {
    expect(render("**bold**")).toContain("<strong>bold</strong>");
    expect(render("*italic*")).toContain("<em>italic</em>");
    expect(render("`code`")).toContain("<code>code</code>");
  });

  it("renders unordered and ordered lists", () => {
    const ul = render("- one\n- two");
    expect(ul).toContain("<ul>");
    expect(ul.match(/<li>/g)).toHaveLength(2);

    const ol = render("1. one\n2. two");
    expect(ol).toContain("<ol>");
    expect(ol.match(/<li>/g)).toHaveLength(2);
  });

  it("renders ### and #### as h3 and h4, never h1 or h2", () => {
    // These blocks sit under a heading the page already owns, so emitting a higher
    // level would break the document outline.
    expect(render("### Heading")).toContain("<h3>Heading</h3>");
    expect(render("#### Heading")).toContain("<h4>Heading</h4>");
  });

  it("handles an empty source without throwing", () => {
    expect(render("")).toBe("");
    expect(render("   \n\n  ")).toBe("");
  });

  it("preserves formatting inside a list item", () => {
    const html = render("- an **important** point");
    expect(html).toContain("<strong>important</strong>");
  });

  it("renders the real seeded case-study prose", () => {
    // A paragraph from the Citi Fuel entry, which uses bold inside a multi-block body.
    const html = render(
      "An in-house platform on PostgreSQL, built in three layers.\n\n" +
        "**Backend services** in Python and Node.js: REST APIs, the billing business logic.",
    );
    expect(html.match(/<p>/g)).toHaveLength(2);
    expect(html).toContain("<strong>Backend services</strong>");
  });
});
