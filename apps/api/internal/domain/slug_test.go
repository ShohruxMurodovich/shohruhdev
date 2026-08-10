package domain_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// databaseRule is a transcription of is_valid_slug() from migration
// 20260801090000, copied here character for character.
//
// The point of duplicating it is that TestSlugifyOutputSatisfiesDatabaseRule can
// then assert the Go slugifier against the SQL rule WITHOUT a database. If the
// migration's pattern ever changes, this constant has to change with it, and the
// diff makes that visible in review.
const databaseRule = `^[a-z0-9]+(-[a-z0-9]+)*$`

func TestSlugify(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"lowercases", "PostgreSQL", "postgresql"},
		{"spaces become hyphens", "Clean Architecture", "clean-architecture"},
		{"a dot inside a word", "Next.js", "next-js"},
		{"runs of punctuation collapse", "C++ / Rust", "c-rust"},
		{"leading and trailing separators are dropped", "  --Go--  ", "go"},
		{"digits survive", "HTTP/2 and gRPC", "http-2-and-grpc"},
		{"already a slug", "range-agg", "range-agg"},
		{"ampersand between words", "Design & Systems", "design-systems"},

		// Non-ASCII is dropped rather than transliterated. There is no
		// transliteration table in this codebase, and a guessed mapping becomes a
		// permanent URL.
		{"non-latin script yields nothing", "日本語", ""},
		{"mixed script keeps only the latin part", "Go и Postgres", "go-postgres"},

		{"empty input", "", ""},
		{"punctuation only", "!!!", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := domain.Slugify(tc.in); got != tc.want {
				t.Errorf("Slugify(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestSlugifyOutputSatisfiesDatabaseRule is the one that matters.
//
// Slugify may produce whatever it likes for a given input, but every non-empty
// result MUST satisfy the CHECK constraint — otherwise the failure surfaces as a
// 23514 from Postgres partway through a sync, naming a constraint rather than the
// article that caused it.
func TestSlugifyOutputSatisfiesDatabaseRule(t *testing.T) {
	rule := regexp.MustCompile(databaseRule)

	inputs := []string{
		"PostgreSQL", "Next.js", "C++ / Rust", "  --Go--  ", "HTTP/2 and gRPC",
		"Design & Systems", "Go и Postgres", "a", "9", "-", "--", "a--b",
		"...dots...everywhere...", "TRAILING-", "-LEADING",
		strings.Repeat("very long tag name ", 40),
	}

	for _, in := range inputs {
		got := domain.Slugify(in)
		if got == "" {
			continue // empty is a legal outcome; the caller must reject it
		}
		if !rule.MatchString(got) {
			t.Errorf("Slugify(%q) = %q, which the database CHECK would reject", in, got)
		}
		if len(got) > domain.MaxSlugLen {
			t.Errorf("Slugify(%q) is %d chars, over the %d limit", in, len(got), domain.MaxSlugLen)
		}
		if !domain.IsValidSlug(got) {
			t.Errorf("Slugify(%q) = %q but IsValidSlug says otherwise", in, got)
		}
	}
}

// TestSlugifyTruncationDoesNotEndInHyphen covers the case that produced an invalid
// slug in an earlier draft: cutting at exactly MaxSlugLen can land on a separator,
// and a trailing hyphen fails the pattern.
func TestSlugifyTruncationDoesNotEndInHyphen(t *testing.T) {
	// "ab-" repeated puts a hyphen at every third position, so some truncation
	// point lands on one.
	for n := 60; n < 120; n++ {
		got := domain.Slugify(strings.Repeat("ab ", n))
		if got == "" {
			continue
		}
		if strings.HasSuffix(got, "-") {
			t.Fatalf("slug ends in a hyphen at n=%d: %q", n, got)
		}
		if !domain.IsValidSlug(got) {
			t.Fatalf("invalid slug at n=%d: %q", n, got)
		}
	}
}

func TestIsValidSlug(t *testing.T) {
	valid := []string{"a", "go", "next-js", "http-2", "a-b-c", "9-lives"}
	invalid := []string{
		"", "-leading", "trailing-", "double--hyphen", "Upper", "with space",
		"under_score", "dot.dot", strings.Repeat("a", domain.MaxSlugLen+1),
	}

	for _, s := range valid {
		if !domain.IsValidSlug(s) {
			t.Errorf("IsValidSlug(%q) = false, want true", s)
		}
	}
	for _, s := range invalid {
		if domain.IsValidSlug(s) {
			t.Errorf("IsValidSlug(%q) = true, want false", s)
		}
	}
}
