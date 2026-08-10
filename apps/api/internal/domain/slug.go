package domain

import (
	"regexp"
	"strings"
	"unicode"
)

// slugPattern mirrors the is_valid_slug() function in migration 20260801090000
// exactly: lowercase alphanumerics separated by single hyphens, no leading,
// trailing or doubled hyphens.
//
// Duplicated here rather than relying on the database CHECK alone so a bad slug is
// a validation error naming the field, not a 23514 surfacing from a driver halfway
// through a transaction. The two must stay in step; slug_test.go pins the cases
// where they could drift apart.
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// MaxSlugLen is the database's limit.
const MaxSlugLen = 200

// IsValidSlug reports whether s is a legal slug.
func IsValidSlug(s string) bool {
	return len(s) >= 1 && len(s) <= MaxSlugLen && slugPattern.MatchString(s)
}

// Slugify derives a slug from a display name.
//
// Returns "" when nothing usable survives — which is a real outcome, not an edge
// case: a tag named "日本語" or "→" has no ASCII slug, and there is no
// transliteration table in this codebase to invent one. Callers must treat empty as
// "ask the author for a slug" rather than substituting a generated identifier,
// because a URL nobody can predict is worse than an error at the point of entry.
//
// Unicode letters and digits that are not ASCII are dropped rather than
// transliterated, for the same reason: a wrong guess produces a permanent URL.
func Slugify(name string) string {
	var b strings.Builder
	b.Grow(len(name))

	// pendingHyphen defers writing a separator until a character actually follows
	// it. That single flag is what prevents every leading, trailing and doubled
	// hyphen the pattern forbids, without a post-processing trim pass.
	pendingHyphen := false

	for _, r := range strings.ToLower(name) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			if pendingHyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			pendingHyphen = false
			b.WriteRune(r)
		default:
			// Every run of separators or unmappable characters collapses to one
			// hyphen. "C++ / Rust" becomes "c-rust", not "c-----rust".
			pendingHyphen = true
		}
	}

	out := b.String()
	if len(out) > MaxSlugLen {
		out = out[:MaxSlugLen]
		// The truncation can land on a hyphen, which the pattern rejects.
		out = strings.TrimRight(out, "-")
	}
	return out
}
