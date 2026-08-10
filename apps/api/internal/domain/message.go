package domain

import "github.com/google/uuid"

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
func (m Message) IsLikelySpam() bool { return m.SpamScore >= SpamQuarantineScore }

// ScoreSpam returns a 0–100 heuristic score and a human-readable reason.
//
// A thin adapter onto ScoreSpamCandidate, which comments share. The heuristics
// themselves live in spam.go: two copies of a rule drift the first time one of them
// is tuned, and the tuning always happens in response to whichever queue is noisy
// that week.
//
// A contact message declares no website — the form has no such field — so link
// spam reaches this scorer only through the body.
func ScoreSpam(m Message) (score int, reason string) {
	return ScoreSpamCandidate(SpamCandidate{
		Body:    m.Body,
		Heading: m.Subject,
		// Twenty characters. A legitimate enquiry that is shorter than a tweet is
		// rare enough to be worth a second look, and the use case enforces a
		// ten-character floor before this is ever reached.
		MinBodyLen: 20,
	})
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
