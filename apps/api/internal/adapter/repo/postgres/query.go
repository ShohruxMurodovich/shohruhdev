package postgres

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// safeIdentifier matches a bare lowercase SQL identifier.
//
// Sort columns are already constrained by a per-resource allowlist in the domain
// package, so nothing arbitrary should reach here. This is the second gate: an
// ORDER BY clause is one of the few places a string still has to be interpolated
// rather than bound as a parameter, so an unreachable-in-theory bad value is
// dropped rather than concatenated. Defence in depth on the one construct that
// cannot be parameterised.
var safeIdentifier = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// applySort appends ORDER BY clauses from already-allowlisted sort fields.
//
// fallback is used when the request specified no sort, and is always appended as
// the final tiebreaker even when a sort was given. Without a deterministic last
// key, two rows with equal sort values can swap places between pages and a
// paginating client will see one row twice and miss another entirely.
func applySort(q *gorm.DB, fields []domain.SortField, fallback string) *gorm.DB {
	for _, f := range fields {
		if !safeIdentifier.MatchString(f.Column) {
			// Silently skipped rather than errored: the domain layer already
			// rejected unknown columns with a validation error, so reaching this
			// branch means a bug in this package, not bad input. Dropping the
			// clause degrades ordering; interpolating it would be an injection.
			continue
		}
		direction := "ASC"
		if f.Desc {
			direction = "DESC"
		}
		q = q.Order(f.Column + " " + direction)
	}
	if fallback != "" {
		q = q.Order(fallback)
	}
	return q
}

// applyPage adds LIMIT and OFFSET. PageRequest is always constructed through
// domain.NewPageRequest, which clamps both, so no unbounded scan can get here.
func applyPage(q *gorm.DB, p domain.PageRequest) *gorm.DB {
	return q.Limit(p.Limit()).Offset(p.Offset())
}

// likePattern escapes a user-supplied search term for use with ILIKE.
//
// Without this, a search for "100%" matches every row, and a search for "_" matches
// everything of the right length — the wildcards are the user's input, not the
// query's. The backslash escape has to be declared with ESCAPE at the call site.
func likePattern(term string) string {
	term = strings.ReplaceAll(term, `\`, `\\`)
	term = strings.ReplaceAll(term, "%", `\%`)
	term = strings.ReplaceAll(term, "_", `\_`)
	return "%" + term + "%"
}

// uniqueStrings removes duplicates while preserving order.
//
// Order is preserved because several callers use the result to build a cache key,
// and a set that reshuffles between two identical requests would halve the hit
// rate for no reason.
func uniqueStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// reorder writes a new sort_order for each ID in a single transaction.
//
// Shared by every reorderable resource. One transaction, so a failure halfway
// through cannot leave the list in an order the operator never asked for.
//
// The table name comes from a caller-supplied constant, never from a request.
func reorder(db *gorm.DB, table string, orderedIDs []uuid.UUID) error {
	if len(orderedIDs) == 0 {
		return nil
	}
	if !safeIdentifier.MatchString(table) {
		return fmt.Errorf("postgres: refusing to reorder unsafe table name %q", table)
	}

	return db.Transaction(func(tx *gorm.DB) error {
		for i, id := range orderedIDs {
			res := tx.Table(table).Where("id = ?", id).Update("sort_order", i)
			if res.Error != nil {
				return translate(res.Error)
			}
			// A missing ID means the caller's list is stale — something was
			// deleted between loading the list and saving the order. Failing the
			// whole transaction is right: applying a partial order would silently
			// produce a sequence the operator did not choose.
			if res.RowsAffected == 0 {
				return fmt.Errorf("%w: reorder referenced a missing row", domain.ErrNotFound)
			}
		}
		return nil
	})
}
