package domain

import (
	"strings"

	"github.com/google/uuid"
)

// Message is a contact-form submission.
type Message struct {
	ID      uuid.UUID
	Name    string
	Email   string
	Subject string
	Body    string

	// Company and Budget are optional qualifying fields for client enquiries.
	Company string
	Budget  string

	Status MessageStatus

	// SpamScore is 0–100 from the heuristic check. Kept so a false positive can
	// be reviewed rather than silently dropped — a real enquiry misclassified as
	// spam is a lost client.
	SpamScore  int
	SpamReason string

	// IPHash and UserAgent support abuse triage. The IP is hashed, not stored.
	IPHash    string
	UserAgent string
	// Referrer indicates which page the enquiry came from.
	Referrer string

	// EmailSent records whether the notification actually went out. A message
	// can be persisted successfully while SMTP fails; conflating the two loses
	// enquiries silently.
	EmailSent  bool
	EmailError string

	// Notes is admin-only annotation.
	Notes string

	Timestamps
	SoftDelete
}

// IsLikelySpam reports whether the score crosses the auto-quarantine threshold.
func (m Message) IsLikelySpam() bool { return m.SpamScore >= 70 }

// spamSignals are substrings that, in a personal-site contact form, essentially
// never appear in a legitimate enquiry.
var spamSignals = []string{
	"seo service", "guest post", "backlink", "crypto invest",
	"bitcoin", "casino", "viagra", "loan offer", "click here now",
	"limited time offer", "work from home", "make money fast",
}

// ScoreSpam returns a 0–100 heuristic score and a human-readable reason.
//
// Heuristics, not a filter: the score is stored and the message is kept either
// way. This is deliberate. A personal contact form receives a handful of messages
// a day, so the cost of reviewing a false positive is trivial while the cost of
// discarding a real enquiry is not.
func ScoreSpam(m Message) (score int, reason string) {
	var reasons []string
	body := strings.ToLower(m.Body + " " + m.Subject)

	for _, sig := range spamSignals {
		if strings.Contains(body, sig) {
			score += 35
			reasons = append(reasons, "matched phrase: "+sig)
		}
	}

	// Link-stuffed bodies are the strongest single signal.
	if links := strings.Count(body, "http"); links >= 3 {
		score += 30
		reasons = append(reasons, "excessive links")
	}

	// Very short bodies are usually drive-by submissions.
	if len(strings.TrimSpace(m.Body)) < 20 {
		score += 20
		reasons = append(reasons, "body too short")
	}

	// A body with no spaces is machine-generated.
	if !strings.Contains(strings.TrimSpace(m.Body), " ") {
		score += 25
		reasons = append(reasons, "no word breaks")
	}

	// SHOUTING across a long subject.
	if s := m.Subject; len(s) > 10 && s == strings.ToUpper(s) {
		score += 15
		reasons = append(reasons, "all-caps subject")
	}

	if score > 100 {
		score = 100
	}
	return score, strings.Join(reasons, "; ")
}

// MessageFilter narrows a message list query.
type MessageFilter struct {
	Status         MessageStatus
	Search         string
	IncludeSpam    bool
	IncludeDeleted bool
}

// MessageSortColumns is the `?sort=` allowlist for messages.
var MessageSortColumns = map[string]string{
	"created_at": "created_at",
	"name":       "name",
	"spam_score": "spam_score",
}
