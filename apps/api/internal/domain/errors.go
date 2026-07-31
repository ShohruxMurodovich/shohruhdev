// Package domain holds the entities, value objects and port interfaces that the
// rest of the service is built on.
//
// This package imports nothing but the standard library and github.com/google/uuid.
// That constraint is the whole point of it existing, and it is enforced by depguard
// in .golangci.yml rather than by good intentions. If a GORM tag, a Fiber type or a
// Redis client ever appears in here, the dependency rule has been inverted and the
// architecture is decorative.
package domain

import "errors"

// Sentinel errors. Use cases return these; the HTTP layer maps them to status
// codes in exactly one place (internal/transport/http/response). Handlers never
// pick a status code themselves — that is how the mapping stays consistent across
// forty-odd endpoints instead of drifting per handler.
//
// Compare with errors.Is, never with ==, so wrapped errors still match.
var (
	// ErrNotFound covers "no such row" and "row exists but is soft-deleted".
	// Those are deliberately indistinguishable to the caller: leaking the
	// difference tells an unauthenticated visitor which slugs used to exist.
	ErrNotFound = errors.New("resource not found")

	// ErrConflict is a uniqueness violation — a duplicate slug, an email that
	// is already registered.
	ErrConflict = errors.New("resource conflict")

	// ErrValidation is a rejected input. Carry the per-field detail in a
	// ValidationError rather than in the message.
	ErrValidation = errors.New("validation failed")

	// ErrUnauthorized means no usable credential was presented.
	ErrUnauthorized = errors.New("unauthorized")

	// ErrForbidden means the credential is valid but lacks the required role.
	// Distinct from ErrUnauthorized because the client's remedy differs:
	// refresh the token versus give up.
	ErrForbidden = errors.New("forbidden")

	// ErrTokenExpired is a valid-but-stale access token. The client's correct
	// response is to refresh once and retry, so it must be distinguishable
	// from a malformed or forged token.
	ErrTokenExpired = errors.New("token expired")

	// ErrTokenReused marks a refresh token presented after it was already
	// consumed. This is not an ordinary auth failure — it means the token
	// leaked, because the legitimate holder and someone else both have it.
	// The handler's response is to revoke the entire session family.
	ErrTokenReused = errors.New("refresh token reused")

	// ErrRateLimited signals an exhausted bucket.
	ErrRateLimited = errors.New("rate limit exceeded")

	// ErrDegraded means an optional upstream is unavailable. Endpoints that
	// return it respond 200 with meta.degraded rather than 5xx, so a missing
	// GitHub token renders a skeleton instead of breaking the page.
	ErrDegraded = errors.New("service degraded")

	// ErrUnsupportedMedia rejects an upload whose MIME type is not allowlisted.
	ErrUnsupportedMedia = errors.New("unsupported media type")

	// ErrPayloadTooLarge rejects a body over the configured limit.
	ErrPayloadTooLarge = errors.New("payload too large")
)

// FieldError is one failed field in a validation result.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError carries per-field detail alongside ErrValidation. It unwraps to
// ErrValidation so errors.Is(err, ErrValidation) matches, while handlers that want
// the field list can errors.As it.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string { return ErrValidation.Error() }

// Unwrap lets errors.Is(err, ErrValidation) succeed.
func (e *ValidationError) Unwrap() error { return ErrValidation }

// NewValidationError builds a ValidationError from field/message pairs.
func NewValidationError(fields ...FieldError) *ValidationError {
	return &ValidationError{Fields: fields}
}

// Add appends a field error.
//
// Returns nothing on purpose. It previously returned the receiver to allow
// chaining, which no caller used — and because *ValidationError implements error,
// every `ve.Add(...)` statement then looked to errcheck like a discarded error. A
// linter suppression to enable unused ergonomics is the wrong trade.
func (e *ValidationError) Add(field, message string) {
	e.Fields = append(e.Fields, FieldError{Field: field, Message: message})
}

// HasErrors reports whether anything failed. Use it to decide between returning
// the error and returning nil, so an empty ValidationError is never returned as
// a non-nil error — a classic nil-interface bug.
func (e *ValidationError) HasErrors() bool { return len(e.Fields) > 0 }
