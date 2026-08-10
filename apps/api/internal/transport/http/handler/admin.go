// Package handler — admin endpoints.
package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
)

/*
Shared plumbing for the admin handlers.

Every admin endpoint does the same four things — parse an ID, bind a body, parse
optional dates and IDs out of it, and answer — and each of those has exactly one
way to fail well. These helpers exist so that failing well is the path of least
resistance rather than something each of forty handlers has to remember.

The common thread: an invalid value becomes a VALIDATION error naming its field,
not a 400 with a parser's message. A form can render the first next to the input
that caused it. It can do nothing at all with "invalid character 'x'".
*/

// pathID parses a `:id` route parameter.
func pathID(c fiber.Ctx) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return uuid.Nil, domain.NewValidationError(domain.FieldError{
			Field: "id", Message: "is not a valid id",
		})
	}
	return id, nil
}

// bindJSON binds a request body.
//
// Fiber v3: c.Bind().Body(), not v2's c.BodyParser — nearly every tutorial
// online is still v2, and this is the one place that call now appears.
//
// The error names the body rather than repeating the parser's message. A JSON
// syntax error's text quotes a fragment of the request, and echoing an
// attacker-supplied fragment back into a response is a small reflected-content
// problem that costs nothing to avoid.
func bindJSON(c fiber.Ctx, out any) error {
	if err := c.Bind().Body(out); err != nil {
		return domain.NewValidationError(domain.FieldError{
			Field: "body", Message: "must be valid JSON",
		})
	}
	return nil
}

// optionalID parses an optional UUID field, where empty means nil.
func optionalID(field, raw string) (*uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: field, Message: "is not a valid id",
		})
	}
	return &id, nil
}

// idList parses a list of UUIDs.
func idList(field string, raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(raw))
	for i, value := range raw {
		id, err := uuid.Parse(strings.TrimSpace(value))
		if err != nil {
			return nil, domain.NewValidationError(domain.FieldError{
				Field:   field + "." + strconv.Itoa(i),
				Message: "is not a valid id",
			})
		}
		out = append(out, id)
	}
	return out, nil
}

/*
optionalTime parses an optional RFC 3339 timestamp.

RFC 3339 only, and a date-only form as a convenience. Accepting a looser format
would mean guessing at a timezone, and a publish date that silently lands eleven
hours from where the editor meant is the kind of bug that is blamed on the
scheduler for weeks.
*/
func optionalTime(field, raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return &t, nil
	}
	// A bare date is treated as midnight UTC. Stated, rather than inferred from
	// the server's local zone — which would make the same request mean different
	// things on two machines.
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		utc := t.UTC()
		return &utc, nil
	}
	return nil, domain.NewValidationError(domain.FieldError{
		Field:   field,
		Message: "must be an RFC 3339 timestamp or a YYYY-MM-DD date",
	})
}

// requiredTime parses a mandatory timestamp.
func requiredTime(field, raw string) (time.Time, error) {
	t, err := optionalTime(field, raw)
	if err != nil {
		return time.Time{}, err
	}
	if t == nil {
		return time.Time{}, domain.NewValidationError(domain.FieldError{
			Field: field, Message: "is required",
		})
	}
	return *t, nil
}

// queryBool parses an optional boolean query parameter. Absent means nil, so
// `?featured=false` filters rather than being indistinguishable from no filter.
func queryBool(c fiber.Ctx, key string) (*bool, error) {
	raw := c.Query(key)
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: key, Message: "must be true or false",
		})
	}
	return &value, nil
}

// queryFlag reads a boolean flag where absent means false.
//
// Used for the admin's include_deleted and include_spam switches, where "not
// sent" and "sent false" mean the same thing and there is nothing to distinguish.
func queryFlag(c fiber.Ctx, key string) bool {
	value, err := strconv.ParseBool(c.Query(key))
	return err == nil && value
}

// uuidNil is the zero UUID, named so a call site reads as "no author" rather
// than as a magic value.
var uuidNil = uuid.Nil

// itoa is strconv.Itoa under a shorter name, for building indexed field paths
// like "images.3.media_id" inline.
func itoa(n int) string { return strconv.Itoa(n) }

// noContent answers a successful delete.
//
// 200 with a body rather than 204. A client that has just deleted something
// benefits from a definite acknowledgement, and several HTTP stacks make an empty
// 204 body awkward to distinguish from a dropped connection.
func noContent(c fiber.Ctx, message string) error {
	return response.OK(c, map[string]string{"message": message})
}
