// Package response owns the wire format and the domain-error → HTTP mapping.
//
// Handlers return domain errors and never choose a status code. That is the whole
// reason this package exists: across forty-odd endpoints, "which status is a
// duplicate slug?" must have exactly one answer, and it must live somewhere a
// reviewer can see all of it at once.
package response

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/obs"
)

// Envelope is the success shape. Every endpoint returns this, so a client writes
// one unwrapping helper instead of one per endpoint.
type Envelope struct {
	Data any   `json:"data"`
	Meta *Meta `json:"meta"`
}

// Meta carries pagination and degradation flags.
type Meta struct {
	Page       int   `json:"page,omitempty"`
	PerPage    int   `json:"per_page,omitempty"`
	Total      int64 `json:"total,omitempty"`
	TotalPages int   `json:"total_pages,omitempty"`
	HasNext    bool  `json:"has_next,omitempty"`
	HasPrev    bool  `json:"has_prev,omitempty"`

	// Degraded marks a successful response whose data is missing or stale
	// because an optional upstream was unavailable. The request succeeded; the
	// dependency did not. Clients render a skeleton rather than an error.
	Degraded bool   `json:"degraded,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// ErrorEnvelope is the failure shape.
type ErrorEnvelope struct {
	Error ErrorBody `json:"error"`
	// RequestID is on every error and matches the X-Request-ID header and the
	// request_id in the logs. It is the entire reason a bug report is actionable.
	RequestID string `json:"request_id,omitempty"`
}

// ErrorBody is the error detail.
type ErrorBody struct {
	Code    string              `json:"code"`
	Message string              `json:"message"`
	Details []domain.FieldError `json:"details,omitempty"`
}

// Error codes. Stable strings — clients branch on these, so they are API surface
// and cannot be renamed casually.
const (
	CodeValidation       = "validation_failed"
	CodeUnauthorized     = "unauthorized"
	CodeTokenExpired     = "token_expired"
	CodeForbidden        = "forbidden"
	CodeNotFound         = "not_found"
	CodeConflict         = "conflict"
	CodeUnsupportedMedia = "unsupported_media_type"
	CodePayloadTooLarge  = "payload_too_large"
	CodeRateLimited      = "rate_limited"
	CodeInternal         = "internal_error"
	CodeDegraded         = "service_degraded"
)

// OK sends 200 with data.
func OK(c fiber.Ctx, data any) error {
	return c.Status(fiber.StatusOK).JSON(Envelope{Data: data})
}

// Created sends 201 with data.
func Created(c fiber.Ctx, data any) error {
	return c.Status(fiber.StatusCreated).JSON(Envelope{Data: data})
}

// NoContent sends 204.
func NoContent(c fiber.Ctx) error {
	return c.SendStatus(fiber.StatusNoContent)
}

// Paginated sends 200 with data and pagination metadata.
func Paginated[T any](c fiber.Ctx, page domain.Page[T]) error {
	return c.Status(fiber.StatusOK).JSON(Envelope{
		Data: page.Items,
		Meta: &Meta{
			Page:       page.Page,
			PerPage:    page.PerPage,
			Total:      page.Total,
			TotalPages: page.TotalPages,
			HasNext:    page.HasNext,
			HasPrev:    page.HasPrev,
		},
	})
}

// Degraded sends 200 with a null payload and a reason.
//
// Deliberately not a 5xx. A missing GITHUB_TOKEN is not a server fault, and
// returning 503 would make the heatmap widget render an error state on a page
// that is otherwise entirely healthy.
func Degraded(c fiber.Ctx, reason string) error {
	return c.Status(fiber.StatusOK).JSON(Envelope{
		Data: nil,
		Meta: &Meta{Degraded: true, Reason: reason},
	})
}

// Fail maps a domain error to a status code and body, and logs it.
//
// This function is the only place in the service that decides an error's status
// code. Handlers call `return response.Fail(c, err)` and nothing else.
func Fail(c fiber.Ctx, err error) error {
	ctx := c.Context()
	requestID := obs.RequestID(ctx)
	log := obs.LoggerFor(ctx, slog.Default())

	status, code, message := classify(err)

	body := ErrorEnvelope{
		Error:     ErrorBody{Code: code, Message: message},
		RequestID: requestID,
	}

	// Attach per-field detail when present, so a form can highlight the offending
	// input instead of showing a generic banner.
	var ve *domain.ValidationError
	if errors.As(err, &ve) {
		body.Error.Details = ve.Fields
	}

	// 5xx is a defect: log the real error at error level with the stack context.
	// 4xx is the client's problem: log at debug so a scanner probing for
	// /wp-admin cannot flood the logs.
	if status >= 500 {
		log.Error("request failed",
			slog.String("error", err.Error()),
			slog.String("code", code),
			slog.Int("status", status),
			slog.String("method", c.Method()),
			slog.String("path", c.Path()),
		)
	} else {
		log.Debug("request rejected",
			slog.String("error", err.Error()),
			slog.String("code", code),
			slog.Int("status", status),
		)
	}

	return c.Status(status).JSON(body)
}

// classify maps an error to (status, code, client-safe message).
func classify(err error) (int, string, string) {
	status, code, message := classifyCategory(err)

	// An error that opted in supplies its own text. The category — and therefore
	// the status code — is unchanged; only the message differs, so a caller still
	// branches on `error.code` exactly as before.
	var public domain.PublicMessage
	if errors.As(err, &public) {
		message = public.PublicMessage()
	}
	return status, code, message
}

// classifyCategory maps an error to (status, code, default message).
func classifyCategory(err error) (int, string, string) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return fiber.StatusNotFound, CodeNotFound, "The requested resource was not found"

	case errors.Is(err, domain.ErrConflict):
		return fiber.StatusConflict, CodeConflict, "The resource conflicts with an existing one"

	case errors.Is(err, domain.ErrValidation):
		return fiber.StatusBadRequest, CodeValidation, "Request validation failed"

	case errors.Is(err, domain.ErrTokenExpired):
		// Distinct from ErrUnauthorized so the client knows to refresh and retry
		// rather than redirect to a login page.
		return fiber.StatusUnauthorized, CodeTokenExpired, "The access token has expired"

	case errors.Is(err, domain.ErrTokenReused):
		// The response is deliberately indistinguishable from a plain 401. An
		// attacker holding a stolen token should not learn that reuse detection
		// fired and revoked the family — that is a signal to move faster.
		return fiber.StatusUnauthorized, CodeUnauthorized, "Authentication required"

	case errors.Is(err, domain.ErrUnauthorized):
		return fiber.StatusUnauthorized, CodeUnauthorized, "Authentication required"

	case errors.Is(err, domain.ErrForbidden):
		return fiber.StatusForbidden, CodeForbidden, "You do not have permission to perform this action"

	case errors.Is(err, domain.ErrUnsupportedMedia):
		return fiber.StatusUnsupportedMediaType, CodeUnsupportedMedia, "That file type is not supported"

	case errors.Is(err, domain.ErrPayloadTooLarge):
		return fiber.StatusRequestEntityTooLarge, CodePayloadTooLarge, "The request body is too large"

	case errors.Is(err, domain.ErrRateLimited):
		return fiber.StatusTooManyRequests, CodeRateLimited, "Too many requests — please slow down"

	case errors.Is(err, domain.ErrDegraded):
		return fiber.StatusServiceUnavailable, CodeDegraded, "A required service is temporarily unavailable"
	}

	// Fiber's own errors (404 from the router, 413 from the body limit) arrive
	// here already carrying a status.
	var fe *fiber.Error
	if errors.As(err, &fe) {
		code := CodeInternal
		if fe.Code < 500 {
			code = CodeValidation
		}
		if fe.Code == fiber.StatusNotFound {
			code = CodeNotFound
		}
		return fe.Code, code, fe.Message
	}

	// Anything unrecognised is a defect. The real message goes to the logs and
	// never to the client — an unwrapped database error can disclose schema
	// details, and a wrapped filesystem error can disclose paths.
	return fiber.StatusInternalServerError, CodeInternal, "An unexpected error occurred"
}

// ErrorHandler is Fiber's top-level handler, wired in fiber.Config. It catches
// anything a handler returned or a middleware panicked into.
func ErrorHandler(c fiber.Ctx, err error) error {
	return Fail(c, err)
}
