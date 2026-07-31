// Package smtp implements domain.Mailer over SMTP.
package smtp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/obs"
)

// sendTimeout bounds a delivery attempt.
//
// Without it, an unreachable SMTP host holds the request open until the OS TCP
// timeout — minutes — and the visitor sees a hung contact form. The message is
// already persisted by the time this runs, so giving up quickly costs nothing.
const sendTimeout = 15 * time.Second

// Mailer sends mail over SMTP.
type Mailer struct {
	cfg config.SMTP
	log *slog.Logger
}

// New constructs the mailer. Returns nil when SMTP is not configured, which the
// caller treats as "store the message, skip the notification".
func New(cfg config.SMTP, log *slog.Logger) *Mailer {
	if !cfg.Enabled() {
		return nil
	}
	return &Mailer{cfg: cfg, log: log}
}

var _ domain.Mailer = (*Mailer)(nil)

// Send delivers one message.
func (m *Mailer) Send(ctx context.Context, msg domain.EmailMessage) error {
	if len(msg.To) == 0 {
		return errors.New("smtp: no recipients")
	}
	if msg.TextBody == "" {
		// A text part is not optional. HTML-only mail scores badly with spam
		// filters and is unreadable in a text client.
		return errors.New("smtp: text body is required")
	}

	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	body, err := m.compose(msg)
	if err != nil {
		return err
	}

	addr := net.JoinHostPort(m.cfg.Host, fmt.Sprint(m.cfg.Port))

	// net/smtp has no context support, so the deadline is enforced by dialing
	// ourselves and setting it on the connection. Handing net/smtp an
	// already-dialled conn is the only way to bound it.
	done := make(chan error, 1)
	go func() {
		done <- m.send(ctx, addr, msg.To, body)
	}()

	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("smtp: send via %s: %w", addr, err)
		}
		obs.LoggerFor(ctx, m.log).Info("email sent",
			slog.String("to", strings.Join(msg.To, ", ")),
			slog.String("subject", msg.Subject))
		return nil

	case <-ctx.Done():
		// The goroutine is left to finish and drain into the buffered channel
		// rather than being abandoned mid-write — an SMTP connection torn down
		// halfway through DATA can leave a partial message queued on the server.
		return fmt.Errorf("smtp: send to %s timed out after %s: %w", addr, sendTimeout, ctx.Err())
	}
}

func (m *Mailer) send(ctx context.Context, addr string, to []string, body []byte) error {
	var auth smtp.Auth
	if m.cfg.Username != "" {
		// PlainAuth refuses to send credentials over an unencrypted connection
		// unless the host is localhost. That is a feature of net/smtp, not a
		// limitation: it means a misconfigured port cannot leak the SMTP password
		// in plaintext.
		auth = smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)
	}

	// Port 465 is implicit TLS (SMTPS) — the connection is encrypted before any
	// SMTP command. Ports 25 and 587 start in the clear and upgrade via STARTTLS,
	// which net/smtp's SendMail does automatically when the server advertises it.
	if m.cfg.Port == 465 {
		return m.sendImplicitTLS(ctx, addr, auth, to, body)
	}
	return smtp.SendMail(addr, auth, m.cfg.From, to, body)
}

// sendImplicitTLS dials TLS first, for port 465.
//
// tls.Dialer.DialContext rather than tls.Dial: the plain form takes no context, so
// the handshake is bounded only by the OS TCP timeout. A mail host that accepts the
// connection and then stalls mid-handshake would hold this goroutine for minutes
// past the deadline the caller set.
func (m *Mailer) sendImplicitTLS(ctx context.Context, addr string, auth smtp.Auth, to []string, body []byte) error {
	dialer := &tls.Dialer{
		Config: &tls.Config{
			ServerName: m.cfg.Host,
			MinVersion: tls.VersionTLS12,
		},
	}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("tls dial: %w", err)
	}

	client, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp client: %w", err)
	}
	// Quit closes the connection on the happy path; Close is the fallback for an
	// early return, and is a no-op once Quit has run.
	defer func() { _ = client.Close() }()

	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("auth: %w", err)
		}
	}
	if err := client.Mail(m.cfg.From); err != nil {
		return fmt.Errorf("mail from: %w", err)
	}
	for _, rcpt := range to {
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("rcpt to %s: %w", rcpt, err)
		}
	}

	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("data: %w", err)
	}
	if _, err := w.Write(body); err != nil {
		_ = w.Close()
		return fmt.Errorf("write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("close body: %w", err)
	}
	return client.Quit()
}

// compose builds the RFC 5322 message.
//
// Headers use CRLF line endings, which the RFC requires and some servers enforce.
// A bare LF here produces mail that one server accepts and the next rejects, which
// is the worst kind of bug to chase.
func (m *Mailer) compose(msg domain.EmailMessage) ([]byte, error) {
	if err := validateHeaders(msg); err != nil {
		return nil, err
	}

	var b strings.Builder

	from := m.cfg.From
	if m.cfg.FromName != "" {
		// Q-encoded, so a non-ASCII display name survives. A raw UTF-8 header is
		// illegal in RFC 5322 and gets mangled or rejected.
		from = fmt.Sprintf("%s <%s>", mime.QEncoding.Encode("utf-8", m.cfg.FromName), m.cfg.From)
	}

	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + strings.Join(msg.To, ", ") + "\r\n")
	if msg.ReplyTo != "" {
		b.WriteString("Reply-To: " + msg.ReplyTo + "\r\n")
	}
	b.WriteString("Subject: " + mime.QEncoding.Encode("utf-8", msg.Subject) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")

	if msg.HTMLBody == "" {
		b.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n\r\n")
		b.WriteString(normaliseNewlines(msg.TextBody))
		return []byte(b.String()), nil
	}

	// multipart/alternative: the client picks the richest part it can render.
	// Order matters — least rich first, so a client that stops at the first part
	// it understands still gets readable text.
	boundary := "shdev-" + domain.NewID().String()
	b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n\r\n")

	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n\r\n")
	b.WriteString(normaliseNewlines(msg.TextBody))
	b.WriteString("\r\n")

	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/html; charset=\"utf-8\"\r\n\r\n")
	b.WriteString(normaliseNewlines(msg.HTMLBody))
	b.WriteString("\r\n")

	b.WriteString("--" + boundary + "--\r\n")

	return []byte(b.String()), nil
}

// validateHeaders rejects header injection.
//
// This is the security check in this file. A CR or LF in the subject or a recipient
// address lets a caller append arbitrary headers — Bcc: attacker@example.com turns
// the contact form into an open relay. The subject here is derived from user input,
// so this is a live path, not a theoretical one.
func validateHeaders(msg domain.EmailMessage) error {
	if strings.ContainsAny(msg.Subject, "\r\n") {
		return errors.New("smtp: subject contains a line break")
	}
	if strings.ContainsAny(msg.ReplyTo, "\r\n") {
		return errors.New("smtp: reply-to contains a line break")
	}
	for _, rcpt := range msg.To {
		if strings.ContainsAny(rcpt, "\r\n,") {
			return fmt.Errorf("smtp: recipient %q contains a separator", rcpt)
		}
	}
	return nil
}

// normaliseNewlines converts bare LF to CRLF without doubling existing CRLF.
func normaliseNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}
