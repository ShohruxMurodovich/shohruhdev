package seed

import (
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// Database-authored blog posts.
//
// Almost every article on this site is a git-tracked .mdx file indexed by
// internal/blogsync. This one is deliberately NOT: it is stored in Postgres with
// source='database' and format='markdown', so it travels the untrusted path —
// fetched over HTTP, run through a sanitising remark/rehype chain, rendered without
// dangerouslySetInnerHTML and without any JSX evaluation.
//
// That is the point. The post is about why database-authored content may not be
// MDX, and it is itself the live proof that the sanitised path works: if the split
// were ever broken, this article would be the first thing to render wrongly.

// PostSeed is one seeded article plus the taxonomy it belongs to.
type PostSeed struct {
	Post         domain.BlogPost
	CategorySlug string
	Tags         []string
}

// mustDate parses a YYYY-MM-DD literal from this file.
//
// Panics on failure, which is correct for a package-level constant: the input is a
// literal three lines away, so a parse error is a typo caught the first time the
// binary runs, not a runtime condition to handle.
func mustDate(s string) *time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic("seed: malformed date literal " + s + ": " + err.Error())
	}
	t = t.UTC()
	return &t
}

// Posts are the database-authored articles.
var Posts = []PostSeed{
	{
		CategorySlug: "security",
		Tags:         []string{"Security", "MDX", "Next.js", "Architecture"},
		Post: domain.BlogPost{
			Slug:  "mdx-from-a-database-is-remote-code-execution",
			Title: "MDX from a database is remote code execution",
			Excerpt: "This article is stored in Postgres, so it renders as sanitised Markdown. " +
				"Every other post here is a file in the repository, and those get to run JSX. " +
				"That line is not a style preference.",

			// Markdown, and only Markdown. The CHECK constraint
			// blog_posts_mdx_requires_file_source would reject format='mdx' on this
			// row outright — see migration 20260801090200.
			Format: domain.FormatMarkdown,
			Source: domain.SourceDatabase,

			Status:      domain.PostPublished,
			PublishedAt: mustDate("2026-08-05"),
			Featured:    true,

			MetaDescription: "Why a personal site renders file-authored posts as MDX and " +
				"database-authored posts as sanitised Markdown, and the three independent " +
				"places that boundary is enforced.",

			Body: dbPostBody,
		},
	},
}

// dbPostBody is the article text.
//
// A raw string literal, so the Markdown is readable in the source exactly as it is
// on the page. Backticks appear as ` + "`" + ` concatenations where inline code is
// needed, which is the price of raw literals and cheaper than escaping every line.
const dbPostBody = `MDX is Markdown with JSX in it. That sounds like a formatting feature. It is not: MDX **compiles to JavaScript**, and rendering it means executing that JavaScript on your server and shipping the result to every visitor.

So the question "where did this MDX come from?" is the same question as "whose code am I about to run?"

## The failure mode

Picture the usual setup. Posts live in a database. An admin panel writes them. The article page fetches a post and renders its body as MDX, because MDX is nicer to write.

Now anything that can write a row can execute code in every reader's browser. Not "inject some HTML" — execute code, with the site's origin, its cookies, and its localStorage. The list of things that can write a row is longer than it looks: a compromised admin session, an SQL injection three endpoints away, a mis-scoped API token, a restored backup from a machine nobody audits, a migration someone ran by hand at 2am.

None of those are exotic. They are the ordinary ways databases get written to by accident.

## The split

The rule this site follows is one sentence:

> MDX is compiled only from bytes read off the local filesystem.

A file in the repository went through a pull request. Somebody read the diff. Git records who wrote it and when. That is a real review boundary, and it is the only reason a file can be trusted with code execution.

A database row has none of that. So database-authored posts are Markdown, and Markdown here means: parsed to a syntax tree, run through an allowlist sanitiser, and rendered as React elements — never as HTML injected into the page, and never as JavaScript.

## Enforced in three places, not one

A rule that lives in one place is a rule that survives until someone refactors past it. This one is enforced three times, at three different layers, and each layer would catch a different kind of mistake.

**1. The database refuses the combination.**

	CONSTRAINT blog_posts_mdx_requires_file_source CHECK (
	    format <> 'mdx' OR source = 'file'
	)

A row cannot claim to be MDX and database-authored at the same time. Application code cannot get this wrong, because the storage layer will not hold the value.

**2. The API never sends a body it does not want compiled.**

The check above protects the combination it names — and it is satisfied perfectly by ` + "`source='file', format='mdx', body='<script>…'`" + `. Someone who can write rows can write that.

So the wire shape removes the possibility instead of guarding it. For a file-sourced post the API sends the file *path* and an empty body. The article's text is never transmitted at all. There is consequently no MDX string in any API response for a client to compile, whatever flags that response carries.

**3. The compiler only accepts a path.**

The function that compiles MDX takes a slug and resolves it inside the content directory. It has no parameter that accepts a string of MDX. You cannot hand it an API response, because there is no argument to hand it to.

That is the difference between a rule and a design. A rule says *do not pass network content to the compiler*. A design makes the sentence unspeakable.

## What the sanitised path actually does

The Markdown path never produces an HTML string. The pipeline parses to mdast, converts to hast, applies an allowlist sanitiser, and hands the tree to React's jsx runtime — so the output is React elements, and ` + "`dangerouslySetInnerHTML`" + ` appears nowhere.

Two details do most of the work:

- **Schemes are allowlisted.** ` + "`http:`" + `, ` + "`https:`" + ` and ` + "`mailto:`" + ` survive. ` + "`javascript:`" + ` and ` + "`data:`" + ` do not, and a rejected link keeps its label as plain text rather than vanishing — because a link that silently disappears looks like a rendering bug, and the author needs to see the problem.
- **Raw HTML is text.** ` + "`<img src=x onerror=alert(1)>`" + ` renders as those characters, visibly, on the page.

## The part people get wrong

Sanitising is not the hard part; ` + "`rehype-sanitize`" + ` is well-trodden. The hard part is that MDX and Markdown look identical in a text area.

An author pastes a component into the admin editor. It renders as literal text. They file a bug. Someone helpful "fixes" it by switching the renderer, and the boundary is gone — not through malice, but because the two formats are indistinguishable until one of them executes.

Which is why the enforcement is structural rather than documented. A comment saying *do not render database MDX* is a comment. A function with no string parameter is a compiler error.
`
