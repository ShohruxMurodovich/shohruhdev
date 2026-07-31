package handler

import (
	"log/slog"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/middleware"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/contact"
)

// Contact serves the contact form.
type Contact struct {
	svc *contact.Service
	log *slog.Logger
}

// NewContact constructs the handler.
func NewContact(svc *contact.Service, log *slog.Logger) *Contact {
	return &Contact{svc: svc, log: log}
}

// Submit accepts a contact-form submission.
func (h *Contact) Submit(c fiber.Ctx) error {
	var req dto.ContactRequest
	// Fiber v3: c.Bind().Body(), not v2's c.BodyParser. Nearly every tutorial
	// online is still v2.
	if err := c.Bind().Body(&req); err != nil {
		return response.Fail(c, domain.NewValidationError(domain.FieldError{
			Field: "body", Message: "must be valid JSON",
		}))
	}

	// The honeypot is checked before validation and before any write.
	//
	// The response is a normal 201 with a normal acknowledgement. Answering 400
	// would tell the bot's author which field is the trap, and they would simply
	// stop filling it. Silent acceptance means the operator sees nothing and the
	// bot believes it succeeded.
	if req.Honeypot != "" {
		h.log.Info("contact honeypot triggered; submission discarded",
			slog.String("ip", middleware.ClientIP(c)),
			slog.String("user_agent", c.Get(fiber.HeaderUserAgent)))
		return response.Created(c, dto.ContactResponse{
			Message: "Thanks — your message has been received. I'll reply as soon as I can.",
		})
	}

	msg, err := h.svc.Submit(c.Context(), contact.Submission{
		Name:    req.Name,
		Email:   req.Email,
		Subject: req.Subject,
		Body:    req.Message,
		Company: req.Company,
		Budget:  req.Budget,

		// From the connection and headers, never from the body. A client that
		// could set its own IP would defeat the per-sender quota by sending a
		// different one on every request.
		//
		// middleware.ClientIP rather than c.IP(): the latter returns "" whenever
		// ProxyHeader is set and that header is absent, and an empty hash makes the
		// per-sender quota a no-op.
		RemoteIP:  middleware.ClientIP(c),
		UserAgent: c.Get(fiber.HeaderUserAgent),
		Referrer:  c.Get(fiber.HeaderReferer),
	})
	if err != nil {
		return response.Fail(c, err)
	}

	return response.Created(c, dto.ContactResponseFrom(msg))
}
