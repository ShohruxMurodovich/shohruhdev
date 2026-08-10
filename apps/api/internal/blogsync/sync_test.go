package blogsync_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/blogsync"
)

func TestSplit(t *testing.T) {
	raw := `---
title: A post
excerpt: One line about it
publishedAt: 2026-08-02
category: engineering
tags: [Go, SQL]
featured: true
---

# Heading

Body text.
`

	front, body, err := blogsync.Split(raw)
	if err != nil {
		t.Fatalf("Split returned %v", err)
	}

	if front.Title != "A post" {
		t.Errorf("title = %q", front.Title)
	}
	if front.PublishedAt != "2026-08-02" {
		t.Errorf("publishedAt = %q", front.PublishedAt)
	}
	if !front.Featured {
		t.Error("featured = false, want true")
	}
	if len(front.Tags) != 2 || front.Tags[0] != "Go" || front.Tags[1] != "SQL" {
		t.Errorf("tags = %v", front.Tags)
	}
	if !strings.HasPrefix(body, "# Heading") {
		t.Errorf("body starts with %q", firstLine(body))
	}
	if strings.Contains(body, "title:") {
		t.Error("frontmatter leaked into the body")
	}
}

// TestSplitStopsAtTheFirstClosingDelimiter is the case a naive implementation gets
// wrong: a `---` horizontal rule further down the article must not be mistaken for
// the end of the frontmatter, and — more damaging — the frontmatter must not be
// extended to swallow the prose in between.
func TestSplitStopsAtTheFirstClosingDelimiter(t *testing.T) {
	raw := `---
title: A post
excerpt: Has a horizontal rule
publishedAt: 2026-08-02
---

Intro paragraph.

---

After a horizontal rule.
`

	front, body, err := blogsync.Split(raw)
	if err != nil {
		t.Fatalf("Split returned %v", err)
	}
	if front.Title != "A post" {
		t.Errorf("title = %q", front.Title)
	}
	if !strings.Contains(body, "Intro paragraph.") {
		t.Error("the body lost text that preceded the horizontal rule")
	}
	if !strings.Contains(body, "After a horizontal rule.") {
		t.Error("the body lost text that followed the horizontal rule")
	}
}

func TestSplitRejectsMissingFrontmatter(t *testing.T) {
	for _, raw := range []string{
		"# Just a heading\n\nNo frontmatter here.\n",
		"\n---\ntitle: leading blank line\n---\n",
		"---\ntitle: never closed\n",
	} {
		if _, _, err := blogsync.Split(raw); !errors.Is(err, blogsync.ErrNoFrontmatter) {
			t.Errorf("Split(%q...) error = %v, want ErrNoFrontmatter", firstLine(raw), err)
		}
	}
}

// TestSplitHandlesCRLF covers a file edited on Windows. Left unhandled, every
// value carries a trailing \r — and the date parse then fails on a character that
// is invisible in every editor.
func TestSplitHandlesCRLF(t *testing.T) {
	raw := "---\r\ntitle: A post\r\npublishedAt: 2026-08-02\r\n---\r\n\r\nBody.\r\n"

	front, body, err := blogsync.Split(raw)
	if err != nil {
		t.Fatalf("Split returned %v", err)
	}
	if front.PublishedAt != "2026-08-02" {
		t.Errorf("publishedAt = %q — a stray \\r would break time.Parse", front.PublishedAt)
	}
	if strings.Contains(body, "\r") {
		t.Error("the body still contains carriage returns")
	}
}

// TestSplitHandlesBOM covers a file saved with a UTF-8 byte-order mark, which
// would otherwise fail the `---` prefix check and report missing frontmatter for a
// file that visibly has it.
func TestSplitHandlesBOM(t *testing.T) {
	raw := "\ufeff---\ntitle: A post\npublishedAt: 2026-08-02\n---\n\nBody.\n"

	front, _, err := blogsync.Split(raw)
	if err != nil {
		t.Fatalf("Split returned %v", err)
	}
	if front.Title != "A post" {
		t.Errorf("title = %q", front.Title)
	}
}

func TestSplitRejectsInvalidYAML(t *testing.T) {
	raw := "---\ntitle: [unclosed\n---\n\nBody.\n"

	if _, _, err := blogsync.Split(raw); err == nil {
		t.Fatal("Split accepted malformed YAML")
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
