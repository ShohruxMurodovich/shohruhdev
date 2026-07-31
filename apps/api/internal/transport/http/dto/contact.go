package dto

import "github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"

// ContactRequest is the contact-form body.
//
// Every field is a plain string with no validation tags. Validation lives in the
// use case, not here, because the rules are business rules — a minimum message
// length is a decision about what makes a useful enquiry — and putting them on the
// wire struct would mean the same rules re-declared for every future transport.
type ContactRequest struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Subject string `json:"subject"`
	Message string `json:"message"`
	Company string `json:"company"`
	Budget  string `json:"budget"`

	// Honeypot is a field no human sees. CSS hides it and a real browser leaves it
	// empty; a naive bot fills every input it finds. Cheap, silent, and it never
	// inconveniences a real visitor the way a CAPTCHA does.
	//
	// Named `website` rather than `honeypot` — a bot author reading the HTML would
	// skip an obviously-named trap.
	Honeypot string `json:"website"`
}

// ContactResponse is the acknowledgement.
//
// Deliberately does NOT echo the message back, report the spam score, or say
// whether the notification email was delivered. A submitter learning "your message
// scored 85 and was quarantined" is being handed the information needed to tune
// their way past the filter.
type ContactResponse struct {
	ID string `json:"id"`
	// Message is the human-readable confirmation, identical for accepted and
	// quarantined submissions.
	Message string `json:"message"`
}

// ContactResponseFrom builds the acknowledgement.
func ContactResponseFrom(m *domain.Message) ContactResponse {
	return ContactResponse{
		ID:      m.ID.String(),
		Message: "Thanks — your message has been received. I'll reply as soon as I can.",
	}
}
