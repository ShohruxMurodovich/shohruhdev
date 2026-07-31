// Package project holds the portfolio-project use cases.
package project

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/cached"
)

// Service orchestrates project reads and writes.
type Service struct {
	repo       domain.ProjectRepository
	categories CategoryLister
	cache      domain.Cache
	log        *slog.Logger
}

// CategoryLister is the dependency contract for reading categories.
//
// Narrowed to one method rather than accepting domain.TaxonomyRepository: this
// service lists project categories and must not be able to create or delete one.
// It is also the difference between a one-method test double and an eleven-method
// one.
type CategoryLister interface {
	Categories(ctx context.Context, kind domain.CategoryKind) ([]domain.Category, error)
}

// New constructs the service.
func New(repo domain.ProjectRepository, categories CategoryLister, cache domain.Cache, log *slog.Logger) *Service {
	return &Service{
		repo:       repo,
		categories: categories,
		cache:      cache,
		log:        log,
	}
}

// ListQuery is a validated public list request.
type ListQuery struct {
	Page     int
	PerPage  int
	Sort     string
	Category string
	Tech     []string
	Featured *bool
}

// List returns a page of published projects.
//
// The status filter is set here rather than taken from the caller. A public list
// endpoint that accepted `?status=draft` would serve unpublished work, and the only
// reliable way to prevent that is for the public path to construct the filter
// itself instead of trusting one it was handed.
func (s *Service) List(ctx context.Context, q ListQuery) (domain.Page[domain.Project], error) {
	var zero domain.Page[domain.Project]

	page := domain.NewPageRequest(q.Page, q.PerPage)

	if q.Sort != "" {
		fields, unknown := domain.ParseSort(q.Sort, domain.ProjectSortColumns)
		if len(unknown) > 0 {
			// Reported rather than ignored: silently returning differently-ordered
			// data hides a client typo behind results that look plausible.
			return zero, domain.NewValidationError(domain.FieldError{
				Field: "sort",
				Message: fmt.Sprintf("unknown sort field(s): %s — allowed: %s",
					strings.Join(unknown, ", "), allowedSortFields()),
			})
		}
		page.Sort = fields
	}

	filter := domain.ProjectFilter{
		Status:       domain.ProjectPublished,
		CategorySlug: q.Category,
		Tech:         q.Tech,
		Featured:     q.Featured,
	}

	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceProjects, listCacheKey(filter, page), cached.TTLContent,
		func(ctx context.Context) (domain.Page[domain.Project], error) {
			return s.repo.List(ctx, filter, page)
		},
	)
}

// BySlug returns one published project.
//
// Draft and archived projects are 404, not 403: telling an anonymous visitor that
// a slug exists but is unpublished leaks the content pipeline.
func (s *Service) BySlug(ctx context.Context, slug string) (*domain.Project, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "slug", Message: "is required",
		})
	}

	p, err := cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceProjects, "slug:"+strings.ToLower(slug), cached.TTLContent,
		func(ctx context.Context) (*domain.Project, error) {
			return s.repo.BySlug(ctx, slug)
		},
	)
	if err != nil {
		return nil, err
	}
	if p == nil || !p.IsPublic() {
		return nil, domain.ErrNotFound
	}
	return p, nil
}

// Featured returns the projects the landing page highlights.
func (s *Service) Featured(ctx context.Context, limit int) ([]domain.Project, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceProjects, "featured:"+strconv.Itoa(limit), cached.TTLContent,
		func(ctx context.Context) ([]domain.Project, error) {
			return s.repo.Featured(ctx, limit)
		},
	)
}

// Slugs returns every published slug, for generateStaticParams and the sitemap.
func (s *Service) Slugs(ctx context.Context) ([]string, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceProjects, "slugs", cached.TTLContent,
		s.repo.Slugs,
	)
}

// Filters returns the categories and technologies present in published projects,
// so the filter UI offers only options that actually match something.
//
// One endpoint rather than two, because the filter bar needs both to render and two
// round trips would show it in two stages.
func (s *Service) Filters(ctx context.Context) (*Filters, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceProjects, "filters", cached.TTLContent,
		func(ctx context.Context) (*Filters, error) {
			categories, err := s.categories.Categories(ctx, domain.CategoryProject)
			if err != nil {
				return nil, err
			}
			tech, err := s.repo.DistinctTech(ctx)
			if err != nil {
				return nil, err
			}
			return &Filters{Categories: categories, Tech: tech}, nil
		},
	)
}

// Filters is the filter-bar payload.
type Filters struct {
	Categories []domain.Category
	Tech       []string
}

// RecordView increments a project's view counter.
//
// Fire-and-forget by design: the caller does not wait on it and a failure is logged
// rather than returned. A page must not fail to render because a counter could not
// be written, and the counter is not the reason anyone visits.
func (s *Service) RecordView(ctx context.Context, id uuid.UUID) {
	if err := s.repo.IncrementViews(ctx, id); err != nil {
		s.log.Warn("failed to record project view",
			slog.String("project_id", id.String()),
			slog.String("error", err.Error()))
	}
}

// ---------------------------------------------------------------------------
// internals
// ---------------------------------------------------------------------------

// listCacheKey builds a stable key from every input that changes the result.
//
// Stability matters more than brevity here: if two requests that differ only in
// argument order produced different keys, the cache would silently halve its hit
// rate. Tech is joined in the order given because the caller (the handler) sorts it.
func listCacheKey(f domain.ProjectFilter, p domain.PageRequest) string {
	var b strings.Builder
	b.WriteString("list:p")
	b.WriteString(strconv.Itoa(p.Page))
	b.WriteString(":n")
	b.WriteString(strconv.Itoa(p.PerPage))

	for _, s := range p.Sort {
		b.WriteString(":s")
		b.WriteString(s.Column)
		if s.Desc {
			b.WriteString("-desc")
		}
	}
	if f.CategorySlug != "" {
		b.WriteString(":c")
		b.WriteString(f.CategorySlug)
	}
	if len(f.Tech) > 0 {
		b.WriteString(":t")
		b.WriteString(strings.Join(f.Tech, ","))
	}
	if f.Featured != nil {
		b.WriteString(":f")
		b.WriteString(strconv.FormatBool(*f.Featured))
	}
	return b.String()
}

// allowedSortFields renders the allowlist for an error message, sorted so the text
// is stable across runs — Go map iteration order is randomised, and an error
// message that reshuffles itself is impossible to test against.
func allowedSortFields() string {
	fields := make([]string, 0, len(domain.ProjectSortColumns))
	for name := range domain.ProjectSortColumns {
		fields = append(fields, name)
	}
	slices.Sort(fields)
	return strings.Join(fields, ", ")
}
