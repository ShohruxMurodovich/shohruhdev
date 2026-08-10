package domain

import "strings"

// Spam scoring, shared by contact messages and blog comments.
//
// Heuristics, not a filter. The score is stored and the content is kept either
// way — for a message because a misclassified enquiry is a lost client, for a
// comment because it was going into a moderation queue regardless. Nothing here
// ever discards user input; it only decides which queue it lands in.

// SpamQuarantineScore is the threshold at which content is auto-quarantined
// instead of entering the normal queue.
const SpamQuarantineScore = 70

// spamSignals are substrings that, on a personal site, essentially never appear in
// legitimate writing.
var spamSignals = []string{
	"seo service", "guest post", "backlink", "crypto invest",
	"bitcoin", "casino", "viagra", "loan offer", "click here now",
	"limited time offer", "work from home", "make money fast",
}

// SpamCandidate is the text a scorer examines, decoupled from where it came from.
//
// The struct exists so contact messages and comments share one implementation.
// They differ in what the fields mean — Heading is a message's subject and is
// empty for a comment — but the signals are identical, and two copies of a
// heuristic drift the moment one is tuned.
type SpamCandidate struct {
	Body    string
	Heading string
	// Website is a self-declared URL: a comment's guest site. Link spam is the
	// entire economic reason blog comment spam exists, so its presence is scored
	// even when the body itself looks innocuous.
	Website string
	// MinBodyLen is the length below which a body is treated as a drive-by. It is
	// per-caller because a one-line comment is normal while a one-line enquiry is
	// not.
	MinBodyLen int
}

// ScoreSpamCandidate returns a 0–100 score and a human-readable reason.
func ScoreSpamCandidate(c SpamCandidate) (score int, reason string) {
	var reasons []string
	haystack := strings.ToLower(c.Body + " " + c.Heading)

	for _, sig := range spamSignals {
		if strings.Contains(haystack, sig) {
			score += 35
			reasons = append(reasons, "matched phrase: "+sig)
		}
	}

	// Link-stuffed bodies are the strongest single signal.
	if links := strings.Count(haystack, "http"); links >= 3 {
		score += 30
		reasons = append(reasons, "excessive links")
	}

	if c.MinBodyLen > 0 && len(strings.TrimSpace(c.Body)) < c.MinBodyLen {
		score += 20
		reasons = append(reasons, "body too short")
	}

	// A body with no spaces at all is machine-generated.
	if body := strings.TrimSpace(c.Body); body != "" && !strings.Contains(body, " ") {
		score += 25
		reasons = append(reasons, "no word breaks")
	}

	// SHOUTING across a long heading.
	if h := c.Heading; len(h) > 10 && h == strings.ToUpper(h) {
		score += 15
		reasons = append(reasons, "all-caps subject")
	}

	if c.Website != "" {
		score += 15
		reasons = append(reasons, "self-declared website")
	}

	if score > 100 {
		score = 100
	}
	return score, strings.Join(reasons, "; ")
}
