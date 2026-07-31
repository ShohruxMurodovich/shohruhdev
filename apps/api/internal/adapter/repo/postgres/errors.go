// Package postgres implements the domain's repository ports on top of GORM.
//
// Every method here translates database errors into domain sentinels before
// returning. That translation is the reason the layer exists: a *pgconn.PgError
// with code 23505 means nothing to a use case, and letting it escape would either
// leak schema details to a client or force every caller to import a Postgres
// driver to understand a failure.
package postgres

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// Postgres error codes, from the SQLSTATE table. Named because `"23505"` at a call
// site tells a reader nothing.
const (
	codeUniqueViolation     = "23505"
	codeForeignKeyViolation = "23503"
	codeCheckViolation      = "23514"
	codeNotNullViolation    = "23502"
	codeInvalidTextRepr     = "22P02" // e.g. a value outside an ENUM's domain
	codeStringDataTooLong   = "22001"
)

// translate maps a database error onto a domain sentinel.
//
// The original error is wrapped, not discarded: the domain sentinel is what the
// HTTP layer branches on, and the wrapped detail is what shows up in the log line
// when someone has to work out which constraint fired.
func translate(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case codeUniqueViolation:
			// A duplicate slug is the common case, and the constraint name is the
			// only thing that distinguishes it from a duplicate email.
			return fmt.Errorf("%w: %s", domain.ErrConflict, pgErr.ConstraintName)

		case codeForeignKeyViolation:
			// A reference to something that does not exist. From the client's
			// point of view this is a bad request, not a missing resource: they
			// sent a category_id that is not a category.
			return fmt.Errorf("%w: references a row that does not exist (%s)",
				domain.ErrValidation, pgErr.ConstraintName)

		case codeCheckViolation, codeNotNullViolation, codeStringDataTooLong, codeInvalidTextRepr:
			// The database rejected the shape of the data. Application validation
			// should have caught it first, so reaching here is a validation gap
			// worth seeing in the logs — but it is still the client's input, so
			// 400 rather than 500 is the honest status.
			return fmt.Errorf("%w: %s (%s)", domain.ErrValidation, pgErr.Message, pgErr.ConstraintName)
		}
	}

	// Anything else — a connection failure, a deadlock, a syntax error in a query
	// this package built — is a defect or an outage. Returned unwrapped so the
	// response layer classifies it as 500 and logs the real message.
	return err
}

// notFoundIfEmpty converts a zero-row result into ErrNotFound.
//
// GORM only returns ErrRecordNotFound from First/Take/Last. A Find into a slice
// or a Model().Update() reports zero rows affected instead, which several methods
// here need to treat as a miss.
func notFoundIfEmpty(rowsAffected int64) error {
	if rowsAffected == 0 {
		return domain.ErrNotFound
	}
	return nil
}
