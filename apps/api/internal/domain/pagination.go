package domain

import "strings"

// Pagination bounds for list queries.
const (
	DefaultPage    = 1
	DefaultPerPage = 20
	MaxPerPage     = 100
)

// PageRequest is a normalised, already-clamped list query. Construct it with
// NewPageRequest so an out-of-range value from a query string can never reach a
// repository — `?per_page=100000` would otherwise become an unbounded scan.
type PageRequest struct {
	Page    int
	PerPage int
	Sort    []SortField
	Search  string
}

// SortField is one ordering clause. Column names are validated against a
// per-resource allowlist before they reach SQL; nothing here is interpolated
// from user input without passing through that check.
type SortField struct {
	Column string
	Desc   bool
}

// NewPageRequest clamps page and per-page into range. Zero or negative values
// fall back to defaults rather than erroring, because a missing query parameter
// is not a client mistake.
func NewPageRequest(page, perPage int) PageRequest {
	if page < 1 {
		page = DefaultPage
	}
	switch {
	case perPage < 1:
		perPage = DefaultPerPage
	case perPage > MaxPerPage:
		perPage = MaxPerPage
	}
	return PageRequest{Page: page, PerPage: perPage}
}

// Offset is the SQL OFFSET for this page.
func (p PageRequest) Offset() int { return (p.Page - 1) * p.PerPage }

// Limit is the SQL LIMIT for this page.
func (p PageRequest) Limit() int { return p.PerPage }

// WithSearch attaches a trimmed free-text query.
func (p PageRequest) WithSearch(q string) PageRequest {
	p.Search = strings.TrimSpace(q)
	return p
}

// ParseSort turns a `?sort=-created_at,title` parameter into SortField values,
// keeping only columns present in allowed.
//
// Unknown columns are reported rather than silently dropped: a typo in a sort
// parameter should tell the client, not quietly return differently-ordered data
// that looks correct. The caller decides whether to reject or ignore.
func ParseSort(raw string, allowed map[string]string) (fields []SortField, unknown []string) {
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		desc := strings.HasPrefix(part, "-")
		name := strings.TrimPrefix(part, "-")

		column, ok := allowed[name]
		if !ok {
			unknown = append(unknown, name)
			continue
		}
		fields = append(fields, SortField{Column: column, Desc: desc})
	}
	return fields, unknown
}

// Page is a slice of results plus the metadata needed to render pagination.
type Page[T any] struct {
	Items      []T
	Page       int
	PerPage    int
	Total      int64
	TotalPages int
	HasNext    bool
	HasPrev    bool
}

// NewPage assembles a Page and derives the computed fields, so no caller has to
// get the ceiling division right a second time.
func NewPage[T any](items []T, req PageRequest, total int64) Page[T] {
	totalPages := 0
	if req.PerPage > 0 {
		totalPages = int((total + int64(req.PerPage) - 1) / int64(req.PerPage))
	}
	// Guarantee a non-nil slice: encoding/json renders a nil slice as `null`,
	// and clients that do `data.map(...)` on an empty result would break.
	if items == nil {
		items = []T{}
	}
	return Page[T]{
		Items:      items,
		Page:       req.Page,
		PerPage:    req.PerPage,
		Total:      total,
		TotalPages: totalPages,
		HasNext:    req.Page < totalPages,
		HasPrev:    req.Page > 1,
	}
}
