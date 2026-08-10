package domain_test

import (
	"strings"
	"testing"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

func TestReadingMinutes(t *testing.T) {
	cases := []struct {
		name string
		body string
		want int
	}{
		// Empty is 0, not 1. A post with no text is a data problem and should look
		// like one rather than claiming a minute of reading.
		{"empty", "", 0},
		{"whitespace only", "   \n\t\n  ", 0},

		// Anything non-empty rounds UP to at least a minute — "0 min read" reads
		// like a bug.
		{"one word", "hello", 1},
		{"a short paragraph", strings.Repeat("word ", 50), 1},

		// 200 words per minute exactly.
		{"exactly one minute", strings.Repeat("word ", 200), 1},
		{"one word over", strings.Repeat("word ", 201), 2},
		{"exactly two minutes", strings.Repeat("word ", 400), 2},
		{"a long article", strings.Repeat("word ", 1000), 5},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := domain.ReadingMinutes(tc.body); got != tc.want {
				t.Errorf("ReadingMinutes(%d chars) = %d, want %d", len(tc.body), got, tc.want)
			}
		})
	}
}

// TestReadingMinutesCountsWordsNotSpaces pins the behaviour that separates a word
// counter from a space counter: runs of whitespace, newlines and tabs are one
// separator, not several.
func TestReadingMinutesCountsWordsNotSpaces(t *testing.T) {
	spaced := strings.Repeat("word    \n\n\t  ", 200)
	single := strings.Repeat("word ", 200)

	if got, want := domain.ReadingMinutes(spaced), domain.ReadingMinutes(single); got != want {
		t.Errorf("whitespace changed the estimate: %d vs %d", got, want)
	}
}
