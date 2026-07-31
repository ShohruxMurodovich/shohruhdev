// Package model holds the GORM structs — and the only ones in the codebase.
//
// The domain package describes entities as the business understands them; these
// structs describe rows as Postgres stores them. Keeping them separate costs a
// mapper per entity and buys the dependency rule: nothing inward of this package
// knows GORM exists, so persistence can change without touching business logic.
//
// depguard confines `gorm.io` imports to this directory and its two siblings
// (internal/platform/db and the repo package), so the separation is enforced by
// the build rather than by discipline.
package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Timestamps mirrors the created_at/updated_at pair every table carries.
//
// Both are READ-ONLY to GORM (`->`). The database owns them: `DEFAULT now()` on
// insert and the `attach_updated_at` trigger on update. That is deliberate —
// application clocks drift between hosts, and the raw-SQL migrations and the seed
// command bypass GORM's hooks entirely. One writer of a timestamp means one
// ordering, and it is the database's.
type Timestamps struct {
	CreatedAt time.Time `gorm:"column:created_at;->"`
	UpdatedAt time.Time `gorm:"column:updated_at;->"`
}

// SoftDelete embeds GORM's soft-delete marker.
//
// gorm.DeletedAt (rather than a plain *time.Time) adds `WHERE deleted_at IS NULL`
// to every query automatically. That makes the SAFE behaviour the default, which
// is the right direction for the mistake to fall: forgetting the filter on a
// public endpoint would serve deleted content to visitors, whereas forgetting
// `.Unscoped()` in the admin merely hides a row from an operator who can ask again.
//
// The pitfall this normally carries — soft-deleted rows permanently occupying a
// unique index, so a deleted slug can never be reused — is closed in the
// migrations instead: every uniqueness constraint on a soft-deletable table is a
// partial index `WHERE deleted_at IS NULL`. GORM is never allowed to declare an
// index via struct tag.
type SoftDelete struct {
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;index"`
}

// ---------------------------------------------------------------------------
// text[]
// ---------------------------------------------------------------------------

// TextArray maps a Postgres `text[]` column to a []string.
//
// Hand-written rather than pulled from a library: pgx v5 is already a dependency
// but none of its array types implement database/sql.Scanner, and GORM reaches
// Postgres through database/sql. Adding lib/pq purely for pq.StringArray would
// mean a second Postgres driver in the build for one type.
//
// Round-tripped by TestTextArrayRoundTrip, including the cases that break naive
// implementations: embedded commas, quotes, backslashes, braces, and empty strings.
type TextArray []string

// Value encodes the slice as a Postgres array literal.
//
// Every element is quoted unconditionally. Quoting only "when necessary" means
// deciding what necessary means, and the answer includes the empty string, the
// literal text NULL, leading whitespace, and any of `{},"\`. Always quoting is
// both shorter and correct.
func (a TextArray) Value() (driver.Value, error) {
	if a == nil {
		return "{}", nil
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, s := range a {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		// Backslash first: escaping the quote inserts a backslash, and escaping
		// backslashes afterwards would double it.
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, `"`, `\"`)
		b.WriteString(s)
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String(), nil
}

// Scan decodes a Postgres array literal.
func (a *TextArray) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		*a = TextArray{}
		return nil
	case string:
		return a.parse(v)
	case []byte:
		return a.parse(string(v))
	default:
		return fmt.Errorf("model: cannot scan %T into TextArray", src)
	}
}

func (a *TextArray) parse(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		*a = TextArray{}
		return nil
	}
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return fmt.Errorf("model: malformed array literal %q", s)
	}

	body := s[1 : len(s)-1]
	if strings.TrimSpace(body) == "" {
		*a = TextArray{}
		return nil
	}

	// Preallocate from the comma count. An over-estimate when commas appear
	// inside quoted elements, which costs nothing.
	out := make([]string, 0, strings.Count(body, ",")+1)

	var cur strings.Builder
	var inQuotes, escaped, quoted bool

	flush := func() {
		out = append(out, finishElement(cur.String(), quoted))
		cur.Reset()
		quoted = false
	}

	for i := 0; i < len(body); i++ {
		ch := body[i]
		switch {
		case escaped:
			cur.WriteByte(ch)
			escaped = false
		case ch == '\\':
			escaped = true
		case ch == '"':
			inQuotes = !inQuotes
			// Remember that this element arrived quoted, so a quoted literal
			// "NULL" survives as the four-character string it is.
			quoted = true
		case ch == ',' && !inQuotes:
			flush()
		default:
			cur.WriteByte(ch)
		}
	}
	flush()

	*a = out
	return nil
}

// finishElement post-processes one decoded element.
//
// An unquoted NULL is the SQL null, which becomes the empty string: every text[]
// column here is `NOT NULL DEFAULT '{}'` and a null element would be a data
// defect, but a defect must not fail the read of an entire page.
func finishElement(raw string, quoted bool) string {
	if quoted {
		return raw
	}
	trimmed := strings.TrimSpace(raw)
	if strings.EqualFold(trimmed, "NULL") {
		return ""
	}
	return trimmed
}

// ---------------------------------------------------------------------------
// jsonb
// ---------------------------------------------------------------------------

// JSONColumn adapts any Go value to a jsonb column.
//
// Generic so `JSONColumn[[]domain.ProjectMetric]` is a real type rather than a
// map[string]any that every caller has to re-assert.
type JSONColumn[T any] struct {
	Data T
}

// Value marshals to JSON.
func (j JSONColumn[T]) Value() (driver.Value, error) {
	b, err := json.Marshal(j.Data)
	if err != nil {
		return nil, fmt.Errorf("model: marshal jsonb: %w", err)
	}
	return string(b), nil
}

// Scan unmarshals from JSON.
//
// A NULL column leaves the zero value rather than erroring. The columns are all
// `NOT NULL DEFAULT '[]'`, but a LEFT JOIN that produced no row would otherwise
// take out the whole query.
func (j *JSONColumn[T]) Scan(src any) error {
	var raw []byte
	switch v := src.(type) {
	case nil:
		var zero T
		j.Data = zero
		return nil
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("model: cannot scan %T into JSONColumn", src)
	}
	if len(raw) == 0 {
		var zero T
		j.Data = zero
		return nil
	}
	if err := json.Unmarshal(raw, &j.Data); err != nil {
		return fmt.Errorf("model: unmarshal jsonb: %w", err)
	}
	return nil
}
