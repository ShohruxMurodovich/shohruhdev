// Package contact holds the contact-form use case.
package contact

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// Field length limits, enforced before the database sees the value so the error
// names the field instead of surfacing as a 22001 string-too-long.
const (
	maxNameLen    = 200
	maxEmailLen   = 320 // RFC 5321: 64-char local part + @ + 255-char domain
	maxSubjectLen = 300
	maxBodyLen    = 10_000
	minBodyLen    = 10
	maxCompanyLen = 200
	maxBudgetLen  = 100
)

// perSenderWindow and perSenderMax bound how many messages one sender can leave.
//
// This sits on top of the per-IP middleware rather than replacing it. The
// middleware bucket lives in Redis and resets when Redis restarts; this one counts
// rows that actually landed, which is the number that matters for "has this person
// already sent me five messages today".
const (
	perSenderWindow = 24 * time.Hour
	perSenderMax    = 5
)

// Service handles submissions.
type Service struct {
	repo   domain.MessageRepository
	mailer domain.Mailer
	clock  domain.Clock
	log    *slog.Logger

	// salt anonymises the sender IP. Shared with the analytics salt: both are
	// one-way identifiers for abuse control, and neither is ever reversed.
	salt string
	// notifyTo is where submissions are delivered. Empty means SMTP is not
	// configured, and the message is stored without a notification.
	notifyTo string
	siteName string
}

// Config is the service's configuration.
type Config struct {
	Salt     string
	NotifyTo string
	SiteName string
}

// New constructs the service.
func New(repo domain.MessageRepository, mailer domain.Mailer, clock domain.Clock, log *slog.Logger, cfg Config) *Service {
	return &Service{
		repo:     repo,
		mailer:   mailer,
		clock:    clock,
		log:      log,
		salt:     cfg.Salt,
		notifyTo: cfg.NotifyTo,
		siteName: cfg.SiteName,
	}
}

// Submission is one inbound contact request.
type Submission struct {
	Name    string
	Email   string
	Subject string
	Body    string
	Company string
	Budget  string

	// RemoteIP, UserAgent and Referrer come from the transport layer, never from
	// the request body — a client that could set its own IP would defeat the
	// per-sender limit by sending a different one each time.
	RemoteIP  string
	UserAgent string
	Referrer  string
}

// Submit validates, stores, and notifies.
//
// Storing comes before notifying, and the notification's failure does not fail the
// request. That ordering is the whole design: an enquiry that reached the database
// is recoverable from the admin inbox even if SMTP was down, whereas one that was
// rejected because SMTP was down is simply lost. email_sent and email_error record
// what happened so a failed delivery is visible rather than assumed.
func (s *Service) Submit(ctx context.Context, in Submission) (*domain.Message, error) {
	msg, err := s.validate(in)
	if err != nil {
		return nil, err
	}

	msg.IPHash = s.hashIP(in.RemoteIP)
	msg.UserAgent = truncate(in.UserAgent, 500)
	msg.Referrer = truncate(in.Referrer, 500)

	if err := s.checkSenderQuota(ctx, msg.IPHash); err != nil {
		return nil, err
	}

	// Scored, not filtered. The message is stored either way — a personal contact
	// form gets a handful a day, so reviewing a false positive costs a moment
	// while silently discarding a real enquiry costs a client.
	msg.SpamScore, msg.SpamReason = domain.ScoreSpam(*msg)
	msg.Status = domain.MessageNew
	if msg.IsLikelySpam() {
		msg.Status = domain.MessageSpam
	}

	if err := s.repo.Create(ctx, msg); err != nil {
		return nil, err
	}

	s.notify(ctx, msg)
	return msg, nil
}

// notify sends the notification email and records the outcome on the row.
func (s *Service) notify(ctx context.Context, msg *domain.Message) {
	if s.mailer == nil || s.notifyTo == "" {
		s.log.Info("contact message stored; no mailer configured",
			slog.String("message_id", msg.ID.String()))
		return
	}
	// Quarantined messages are stored but not emailed. An inbox flooded with
	// obvious spam is how real enquiries get missed.
	if msg.Status == domain.MessageSpam {
		s.log.Info("contact message quarantined; notification suppressed",
			slog.String("message_id", msg.ID.String()),
			slog.Int("spam_score", msg.SpamScore))
		return
	}

	err := s.mailer.Send(ctx, domain.EmailMessage{
		To: []string{s.notifyTo},
		// Reply-To, not From. Forging the sender's address in From fails SPF and
		// DKIM at the receiving server and gets the whole domain's mail
		// classified as spam. Reply-To makes "reply" work without impersonation.
		ReplyTo:  msg.Email,
		Subject:  s.notificationSubject(msg),
		TextBody: notificationText(msg),
		HTMLBody: notificationHTML(msg),
	})

	msg.EmailSent = err == nil
	if err != nil {
		msg.EmailError = truncate(err.Error(), 500)
		s.log.Error("contact notification failed; message is stored and visible in the admin inbox",
			slog.String("message_id", msg.ID.String()),
			slog.String("error", err.Error()))
	}

	// Persist the delivery outcome. A failure here is logged and dropped: the
	// message itself is already safe, and the only loss is knowing whether the
	// email went out.
	if err := s.repo.Update(ctx, msg); err != nil {
		s.log.Warn("failed to record notification outcome",
			slog.String("message_id", msg.ID.String()),
			slog.String("error", err.Error()))
	}
}

func (s *Service) notificationSubject(msg *domain.Message) string {
	subject := msg.Subject
	if subject == "" {
		subject = "New enquiry"
	}
	return fmt.Sprintf("[%s] %s — %s", s.siteName, subject, msg.Name)
}

// checkSenderQuota rejects a sender who has already submitted too many messages.
func (s *Service) checkSenderQuota(ctx context.Context, ipHash string) error {
	if ipHash == "" {
		return nil
	}
	since := s.clock.Now().Add(-perSenderWindow)

	n, err := s.repo.CountRecentByIPHash(ctx, ipHash, since)
	if err != nil {
		// A quota check that cannot run must not block a legitimate enquiry. The
		// per-IP middleware is still in front of this, so failing open here does
		// not leave the endpoint unprotected.
		s.log.Warn("sender quota check failed; allowing the submission",
			slog.String("error", err.Error()))
		return nil
	}
	if n >= perSenderMax {
		return fmt.Errorf("%w: %d messages in the last %s", domain.ErrRateLimited, n, perSenderWindow)
	}
	return nil
}

// hashIP produces a non-reversible sender identifier.
//
// Salted SHA-256, and the IP itself is never stored. An unsalted hash of an IPv4
// address is trivially reversible — the whole space is 2^32 and fits in a rainbow
// table on a laptop — so the salt is what makes this anonymisation rather than
// obfuscation.
func (s *Service) hashIP(ip string) string {
	if ip == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s.salt + "|" + ip))
	return hex.EncodeToString(sum[:])
}

// validate checks and normalises the submission.
//
// Every field is checked and every failure collected, so a form with three problems
// reports three problems. Returning on the first would make the user resubmit three
// times to discover them.
func (s *Service) validate(in Submission) (*domain.Message, error) {
	ve := domain.NewValidationError()

	name := strings.TrimSpace(in.Name)
	switch {
	case name == "":
		ve.Add("name", "is required")
	case utf8.RuneCountInString(name) > maxNameLen:
		ve.Add("name", fmt.Sprintf("must be at most %d characters", maxNameLen))
	}

	email := strings.TrimSpace(strings.ToLower(in.Email))
	switch {
	case email == "":
		ve.Add("email", "is required")
	case len(email) > maxEmailLen:
		ve.Add("email", fmt.Sprintf("must be at most %d characters", maxEmailLen))
	case !looksLikeEmail(email):
		ve.Add("email", "must be a valid email address")
	}

	subject := strings.TrimSpace(in.Subject)
	if utf8.RuneCountInString(subject) > maxSubjectLen {
		ve.Add("subject", fmt.Sprintf("must be at most %d characters", maxSubjectLen))
	}

	body := strings.TrimSpace(in.Body)
	switch {
	case body == "":
		ve.Add("message", "is required")
	case utf8.RuneCountInString(body) < minBodyLen:
		ve.Add("message", fmt.Sprintf("must be at least %d characters", minBodyLen))
	case utf8.RuneCountInString(body) > maxBodyLen:
		ve.Add("message", fmt.Sprintf("must be at most %d characters", maxBodyLen))
	}

	company := strings.TrimSpace(in.Company)
	if utf8.RuneCountInString(company) > maxCompanyLen {
		ve.Add("company", fmt.Sprintf("must be at most %d characters", maxCompanyLen))
	}

	budget := strings.TrimSpace(in.Budget)
	if utf8.RuneCountInString(budget) > maxBudgetLen {
		ve.Add("budget", fmt.Sprintf("must be at most %d characters", maxBudgetLen))
	}

	if ve.HasErrors() {
		return nil, ve
	}

	return &domain.Message{
		Name:    name,
		Email:   email,
		Subject: subject,
		Body:    body,
		Company: company,
		Budget:  budget,
	}, nil
}

// looksLikeEmail is a shape check, matching the database's CHECK constraint.
//
// Deliberately permissive. The only real validation of an email address is
// delivering to it, and strict patterns reject valid addresses — apostrophes, plus
// tags, new TLDs — far more often than they catch a typo. Rejecting a real client's
// address is the expensive failure here.
func looksLikeEmail(s string) bool {
	at := strings.IndexByte(s, '@')
	if at <= 0 || at == len(s)-1 {
		return false
	}
	local, domainPart := s[:at], s[at+1:]
	if strings.ContainsAny(local, " \t\n") || strings.ContainsAny(domainPart, " \t\n@") {
		return false
	}
	dot := strings.LastIndexByte(domainPart, '.')
	return dot > 0 && dot < len(domainPart)-1
}

// truncate caps a string at n bytes without splitting a multi-byte rune.
//
// Cutting mid-rune produces invalid UTF-8, which Postgres rejects outright on a
// text column — so a long user agent would fail the whole insert.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := s[:n]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}
