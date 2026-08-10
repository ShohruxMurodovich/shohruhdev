package domain

import (
	"strings"
	"unicode"
)

// wordsPerMinute is the reading speed the estimate assumes.
//
// 200 is the low end of the usual 200–250 range for adult prose, chosen
// deliberately: this is technical writing with code in it, which is read more
// slowly than prose, and an estimate that runs short is a small annoyance while one
// that runs long makes the reader feel they were misled.
const wordsPerMinute = 200

// ReadingMinutes estimates how long a post takes to read, always at least 1.
//
// Computed once on write and stored, never per request. The value cannot change
// between writes, so recomputing it on every read would be work repeated for an
// answer that is already known — and it would have to be repeated identically in
// the API, the RSS feed and the OG image, which is three chances to disagree.
//
// Markdown and MDX syntax is counted as words, which slightly overestimates. The
// alternative — parsing the body to strip syntax — would make this function depend
// on a Markdown parser to produce a number that is rounded to the minute anyway.
func ReadingMinutes(body string) int {
	words := 0
	inWord := false

	// A hand-rolled scan rather than strings.Fields, which allocates a slice of
	// every word in the document to then take its length. A blog post is not large
	// enough for that to matter on its own; doing it on every save of every post
	// for a number that gets divided by 200 is simply waste.
	for _, r := range body {
		if unicode.IsSpace(r) {
			inWord = false
			continue
		}
		if !inWord {
			words++
			inWord = true
		}
	}

	minutes := words / wordsPerMinute
	if words%wordsPerMinute != 0 {
		minutes++
	}
	if minutes < 1 && strings.TrimSpace(body) != "" {
		minutes = 1
	}
	// An empty body is 0 minutes, not 1. A post with no text is a data problem and
	// should look like one rather than claiming a minute of reading.
	return minutes
}
