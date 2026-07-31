package contact

import (
	"fmt"
	"html"
	"strings"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// notificationText renders the plain-text body.
//
// Text is required and HTML is optional, not the other way round: a text-only email
// is valid and readable everywhere, an HTML-only email is neither.
func notificationText(m *domain.Message) string {
	var b strings.Builder

	fmt.Fprintf(&b, "New enquiry from %s\n", m.Name)
	fmt.Fprintf(&b, "Email:   %s\n", m.Email)
	if m.Company != "" {
		fmt.Fprintf(&b, "Company: %s\n", m.Company)
	}
	if m.Budget != "" {
		fmt.Fprintf(&b, "Budget:  %s\n", m.Budget)
	}
	if m.Subject != "" {
		fmt.Fprintf(&b, "Subject: %s\n", m.Subject)
	}
	if m.Referrer != "" {
		fmt.Fprintf(&b, "Page:    %s\n", m.Referrer)
	}
	if m.SpamScore > 0 {
		// Surfaced rather than hidden. A borderline score is exactly when the
		// reader wants to know why the heuristic flinched.
		fmt.Fprintf(&b, "Spam:    %d/100 (%s)\n", m.SpamScore, m.SpamReason)
	}

	b.WriteString("\n---\n\n")
	b.WriteString(m.Body)
	b.WriteString("\n\n---\n")
	fmt.Fprintf(&b, "Reply directly to this email to answer %s.\n", m.Name)

	return b.String()
}

// notificationHTML renders the HTML body.
//
// Every interpolated value goes through html.EscapeString. The name, subject and
// body are attacker-controlled: a submission containing a <script> tag would
// otherwise execute in whatever renders this mail, and some webmail clients still
// do more with inline markup than they should. The body's newlines are converted to
// <br> only after escaping, so the escaping cannot be bypassed by the conversion.
func notificationHTML(m *domain.Message) string {
	var b strings.Builder

	b.WriteString(`<div style="font-family:ui-sans-serif,system-ui,-apple-system,Segoe UI,Helvetica,Arial,sans-serif;` +
		`max-width:640px;margin:0 auto;color:#16181a;line-height:1.6">`)

	fmt.Fprintf(&b, `<h2 style="margin:0 0 16px;font-size:18px">New enquiry from %s</h2>`,
		html.EscapeString(m.Name))

	b.WriteString(`<table style="border-collapse:collapse;font-size:14px;margin-bottom:20px">`)
	row(&b, "Email", m.Email)
	if m.Company != "" {
		row(&b, "Company", m.Company)
	}
	if m.Budget != "" {
		row(&b, "Budget", m.Budget)
	}
	if m.Subject != "" {
		row(&b, "Subject", m.Subject)
	}
	if m.Referrer != "" {
		row(&b, "Page", m.Referrer)
	}
	if m.SpamScore > 0 {
		row(&b, "Spam score", fmt.Sprintf("%d/100 — %s", m.SpamScore, m.SpamReason))
	}
	b.WriteString(`</table>`)

	// #006295 as a fill with white ink on top is the one role the brand colour is
	// verified for. As a border on white it reads as a quiet accent.
	b.WriteString(`<div style="border-left:3px solid #006295;padding:4px 0 4px 16px;font-size:15px;white-space:pre-wrap">`)
	b.WriteString(strings.ReplaceAll(html.EscapeString(m.Body), "\n", "<br>"))
	b.WriteString(`</div>`)

	fmt.Fprintf(&b,
		`<p style="margin:24px 0 0;font-size:13px;color:#5b6165">Reply directly to this email to answer %s.</p>`,
		html.EscapeString(m.Name))
	b.WriteString(`</div>`)

	return b.String()
}

func row(b *strings.Builder, label, value string) {
	fmt.Fprintf(b,
		`<tr><td style="padding:2px 16px 2px 0;color:#5b6165;vertical-align:top">%s</td>`+
			`<td style="padding:2px 0"><strong>%s</strong></td></tr>`,
		html.EscapeString(label), html.EscapeString(value))
}
