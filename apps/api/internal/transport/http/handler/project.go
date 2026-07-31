package handler

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/project"
)

// maxTechFilters caps how many tech values one query may combine.
//
// Without a cap, `?tech=a&tech=b&…` a thousand times over builds a thousand-element
// array for the @> operator and a cache key kilobytes long. Six is more than any
// real filter UI offers.
const maxTechFilters = 6

// Project serves the portfolio endpoints.
type Project struct {
	svc          *project.Service
	mediaBaseURL string
}

// NewProject constructs the handler.
func NewProject(svc *project.Service, mediaBaseURL string) *Project {
	return &Project{svc: svc, mediaBaseURL: mediaBaseURL}
}

// List returns a page of published projects.
func (h *Project) List(c fiber.Ctx) error {
	q := project.ListQuery{
		Page:     queryInt(c, "page", 0),
		PerPage:  queryInt(c, "per_page", 0),
		Sort:     c.Query("sort"),
		Category: strings.TrimSpace(c.Query("category")),
		Tech:     techFilters(c),
	}

	// Absent means "no featured filter"; present means filter on the parsed value.
	// Distinguishing the two matters — `?featured=false` must return the
	// non-featured projects, not all of them.
	if raw := c.Query("featured"); raw != "" {
		featured, err := strconv.ParseBool(raw)
		if err != nil {
			return response.Fail(c, domain.NewValidationError(domain.FieldError{
				Field: "featured", Message: "must be true or false",
			}))
		}
		q.Featured = &featured
	}

	page, err := h.svc.List(c.Context(), q)
	if err != nil {
		return response.Fail(c, err)
	}

	cards := make([]dto.ProjectCard, 0, len(page.Items))
	for _, p := range page.Items {
		cards = append(cards, dto.ProjectCardFrom(p, h.mediaBaseURL))
	}

	return response.Paginated(c, domain.Page[dto.ProjectCard]{
		Items:      cards,
		Page:       page.Page,
		PerPage:    page.PerPage,
		Total:      page.Total,
		TotalPages: page.TotalPages,
		HasNext:    page.HasNext,
		HasPrev:    page.HasPrev,
	})
}

// BySlug returns one project's case study.
func (h *Project) BySlug(c fiber.Ctx) error {
	p, err := h.svc.BySlug(c.Context(), c.Params("slug"))
	if err != nil {
		return response.Fail(c, err)
	}

	// The view is recorded before the response is written, on the request
	// goroutine. Deliberately NOT in a `go func()`: Fiber's Ctx is pooled and
	// reclaimed when the handler returns, so a goroutine that outlives the handler
	// and touches c.Context() is a use-after-free. One indexed UPDATE is
	// sub-millisecond, which is cheaper than the machinery needed to do it safely
	// off-request.
	h.svc.RecordView(c.Context(), p.ID)

	return response.OK(c, dto.ProjectDetailFrom(*p, h.mediaBaseURL))
}

// Featured returns the landing page's highlighted projects.
func (h *Project) Featured(c fiber.Ctx) error {
	projects, err := h.svc.Featured(c.Context(), queryInt(c, "limit", 6))
	if err != nil {
		return response.Fail(c, err)
	}

	cards := make([]dto.ProjectCard, 0, len(projects))
	for _, p := range projects {
		cards = append(cards, dto.ProjectCardFrom(p, h.mediaBaseURL))
	}
	return response.OK(c, cards)
}

// Slugs returns every published slug.
//
// Exists for generateStaticParams and the sitemap. A dedicated endpoint rather than
// paging the full list: the build only needs the slugs, and fetching complete
// project payloads to extract one field each would be wasteful at build time and
// slow the build for no reason.
func (h *Project) Slugs(c fiber.Ctx) error {
	slugs, err := h.svc.Slugs(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, slugs)
}

// Filters returns the categories and technologies present in published projects.
func (h *Project) Filters(c fiber.Ctx) error {
	filters, err := h.svc.Filters(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.ProjectFiltersFrom(filters))
}

// techFilters reads and normalises repeated `?tech=` parameters.
//
// Sorted, so `?tech=Go&tech=React` and `?tech=React&tech=Go` produce the same cache
// key rather than two entries for one result. Deduplicated for the same reason, and
// because `tech_stack @> ARRAY['Go','Go']` is a pointless query.
func techFilters(c fiber.Ctx) []string {
	raw := c.Request().URI().QueryArgs().PeekMulti("tech")
	if len(raw) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, b := range raw {
		// Comma-separated values are accepted too, since `?tech=Go,React` is the
		// form a URL-building client naturally produces.
		for _, part := range strings.Split(string(b), ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if _, dup := seen[part]; dup {
				continue
			}
			seen[part] = struct{}{}
			out = append(out, part)
			if len(out) == maxTechFilters {
				sortStrings(out)
				return out
			}
		}
	}
	sortStrings(out)
	return out
}
