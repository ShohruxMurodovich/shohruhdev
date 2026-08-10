package project

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/cached"
)

/*
Admin writes.

In the same package as the reads, and deliberately: every write has to invalidate
the cache the reads populate, and the key family is knowledge that belongs in one
place. Split into an `admin` package, this file would either import the cache
constants from here — an import in the wrong direction — or restate them, which is
how a write ends up bumping the wrong epoch and serving stale content nobody can
explain.

Each of these is a WRITE PATH, so each states the filter it works over rather than
accepting one. AdminList is the exception, and the reason it exists: an
administrator legitimately needs to see drafts and archived work, which the public
List refuses to show by construction.
*/

// AdminListQuery is a list request from the panel.
type AdminListQuery struct {
	Page    int
	PerPage int
	Sort    string
	// Status empty means every status, which is the point of the admin list.
	Status         domain.ProjectStatus
	Category       string
	Search         string
	Featured       *bool
	IncludeDeleted bool
}

// AdminList returns a page across every status.
//
// Never cached. The panel must show a change the instant it is saved, and a
// five-minute cache on the editing surface is how somebody edits the same thing
// twice believing the first save was lost.
func (s *Service) AdminList(ctx context.Context, q AdminListQuery) (domain.Page[domain.Project], error) {
	var zero domain.Page[domain.Project]

	page := domain.NewPageRequest(q.Page, q.PerPage)
	if q.Sort != "" {
		fields, unknown := domain.ParseSort(q.Sort, domain.ProjectSortColumns)
		if len(unknown) > 0 {
			return zero, domain.NewValidationError(domain.FieldError{
				Field: "sort",
				Message: fmt.Sprintf("unknown sort field(s): %s — allowed: %s",
					strings.Join(unknown, ", "), allowedSortFields()),
			})
		}
		page.Sort = fields
	}
	if len(page.Sort) == 0 {
		page.Sort = []domain.SortField{{Column: "sort_order", Desc: false}}
	}

	if q.Status != "" && !q.Status.Valid() {
		return zero, domain.NewValidationError(domain.FieldError{
			Field: "status", Message: "must be one of draft, published, archived",
		})
	}

	return s.repo.List(ctx, domain.ProjectFilter{
		Status:         q.Status,
		CategorySlug:   q.Category,
		Search:         q.Search,
		Featured:       q.Featured,
		IncludeDeleted: q.IncludeDeleted,
	}, page)
}

// ByID loads one project for editing, whatever its status.
func (s *Service) ByID(ctx context.Context, id uuid.UUID) (*domain.Project, error) {
	return s.repo.ByID(ctx, id)
}

// WriteInput is a create or update from the panel.
//
// A distinct type from domain.Project, not an alias. It carries only what an
// editor may set — no ViewCount, no timestamps, no ID — so "the admin cannot
// rewrite the view counter" is a property of the type rather than a rule somebody
// has to remember while writing the handler.
type WriteInput struct {
	Slug    string
	Title   string
	Summary string

	Problem      string
	Solution     string
	Challenges   string
	Architecture string

	Role      string
	Company   string
	TechStack []string
	Metrics   []domain.ProjectMetric

	CategoryID *uuid.UUID

	RepoURL      string
	LiveURL      string
	CaseStudyURL string

	CoverImageID *uuid.UUID

	Status   domain.ProjectStatus
	Featured bool

	StartedAt *time.Time
	EndedAt   *time.Time

	MetaTitle       string
	MetaDescription string
}

// Create adds a project.
func (s *Service) Create(ctx context.Context, in WriteInput) (*domain.Project, error) {
	project, err := s.build(domain.Project{}, in)
	if err != nil {
		return nil, err
	}

	if err := s.repo.Create(ctx, project); err != nil {
		return nil, err
	}
	s.invalidate(ctx)

	s.log.Info("project created",
		slog.String("id", project.ID.String()),
		slog.String("slug", project.Slug),
		slog.String("status", string(project.Status)))
	return project, nil
}

// Update replaces the editable fields of an existing project.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in WriteInput) (*domain.Project, error) {
	existing, err := s.repo.ByID(ctx, id)
	if err != nil {
		return nil, err
	}

	project, err := s.build(*existing, in)
	if err != nil {
		return nil, err
	}
	project.ID = id

	if err := s.repo.Update(ctx, project); err != nil {
		return nil, err
	}
	s.invalidate(ctx)

	s.log.Info("project updated",
		slog.String("id", id.String()), slog.String("slug", project.Slug))
	return project, nil
}

/*
build validates and normalises, starting from the existing row.

Starting from `existing` rather than a zero value is what makes an update
preserve everything the panel does not send — the view counter, the sort order,
the timestamps. Building from zero would silently reset them, and a view count
that resets on every edit is the kind of bug that is noticed months later and
never explained.
*/
func (s *Service) build(base domain.Project, in WriteInput) (*domain.Project, error) {
	var fields []domain.FieldError

	title := strings.TrimSpace(in.Title)
	if title == "" {
		fields = append(fields, domain.FieldError{Field: "title", Message: "is required"})
	}
	if len(title) > maxTitleLen {
		fields = append(fields, domain.FieldError{
			Field: "title", Message: fmt.Sprintf("must be at most %d characters", maxTitleLen),
		})
	}

	summary := strings.TrimSpace(in.Summary)
	if summary == "" {
		fields = append(fields, domain.FieldError{Field: "summary", Message: "is required"})
	}
	if len(summary) > maxSummaryLen {
		fields = append(fields, domain.FieldError{
			Field: "summary", Message: fmt.Sprintf("must be at most %d characters", maxSummaryLen),
		})
	}

	// The slug is derived from the title when not given, and normalised when it
	// is. A hand-typed slug with a space or a capital would produce a URL that
	// only works when escaped, and a citext unique index that matches things the
	// editor thinks are different.
	slug := domain.Slugify(in.Slug)
	if slug == "" {
		slug = domain.Slugify(title)
	}
	if slug == "" {
		fields = append(fields, domain.FieldError{
			Field:   "slug",
			Message: "could not be derived from the title; provide one explicitly",
		})
	}

	status := in.Status
	if status == "" {
		status = domain.ProjectDraft
	}
	if !status.Valid() {
		fields = append(fields, domain.FieldError{
			Field: "status", Message: "must be one of draft, published, archived",
		})
	}

	for _, link := range []struct{ field, value string }{
		{"repo_url", in.RepoURL},
		{"live_url", in.LiveURL},
		{"case_study_url", in.CaseStudyURL},
	} {
		if err := validateURL(link.value); err != nil {
			fields = append(fields, domain.FieldError{Field: link.field, Message: err.Error()})
		}
	}

	// An end before a start is not a validation nicety: the site renders
	// durations from this pair, and a negative one prints as nonsense.
	if in.StartedAt != nil && in.EndedAt != nil && in.EndedAt.Before(*in.StartedAt) {
		fields = append(fields, domain.FieldError{
			Field: "ended_at", Message: "must not be before started_at",
		})
	}

	for i, metric := range in.Metrics {
		if strings.TrimSpace(metric.Label) == "" || strings.TrimSpace(metric.Value) == "" {
			fields = append(fields, domain.FieldError{
				Field:   fmt.Sprintf("metrics.%d", i),
				Message: "needs both a label and a value",
			})
		}
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	out := base
	out.Slug = slug
	out.Title = title
	out.Summary = summary
	out.Problem = strings.TrimSpace(in.Problem)
	out.Solution = strings.TrimSpace(in.Solution)
	out.Challenges = strings.TrimSpace(in.Challenges)
	out.Architecture = strings.TrimSpace(in.Architecture)
	out.Role = strings.TrimSpace(in.Role)
	out.Company = strings.TrimSpace(in.Company)
	out.TechStack = cleanStrings(in.TechStack)
	out.Metrics = cleanMetrics(in.Metrics)
	out.CategoryID = in.CategoryID
	out.RepoURL = strings.TrimSpace(in.RepoURL)
	out.LiveURL = strings.TrimSpace(in.LiveURL)
	out.CaseStudyURL = strings.TrimSpace(in.CaseStudyURL)
	out.CoverImageID = in.CoverImageID
	out.Status = status
	out.Featured = in.Featured
	out.StartedAt = in.StartedAt
	out.EndedAt = in.EndedAt
	out.MetaTitle = strings.TrimSpace(in.MetaTitle)
	out.MetaDescription = strings.TrimSpace(in.MetaDescription)

	return &out, nil
}

// Field length ceilings, matching the schema's CHECK constraints. Enforced here
// so an over-long value is a named field error rather than a 500 from Postgres.
const (
	maxTitleLen   = 200
	maxSummaryLen = 500
)

// Delete moves a project to the bin. The slug stays reserved until it is purged —
// the unique index is partial on `deleted_at IS NULL`, so a restore cannot find
// its own slug taken.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	s.log.Info("project deleted", slog.String("id", id.String()))
	return nil
}

// Restore brings a deleted project back.
func (s *Service) Restore(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.Restore(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	s.log.Info("project restored", slog.String("id", id.String()))
	return nil
}

// Purge removes a project permanently, freeing its slug.
func (s *Service) Purge(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.Purge(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	s.log.Warn("project purged permanently", slog.String("id", id.String()))
	return nil
}

// Reorder sets the manual sort order.
//
// The whole ordered list is sent, not a pair of indices. Sending "move 3 to
// position 1" makes every client responsible for reconstructing the resulting
// order identically to the server's, and two editors doing it at once produce two
// different lists. A full list is idempotent and has one obvious meaning.
func (s *Service) Reorder(ctx context.Context, orderedIDs []uuid.UUID) error {
	if len(orderedIDs) == 0 {
		return domain.NewValidationError(domain.FieldError{
			Field: "ids", Message: "must not be empty",
		})
	}
	seen := make(map[uuid.UUID]bool, len(orderedIDs))
	for _, id := range orderedIDs {
		if seen[id] {
			return domain.NewValidationError(domain.FieldError{
				Field:   "ids",
				Message: "contains a duplicate: " + id.String(),
			})
		}
		seen[id] = true
	}

	if err := s.repo.Reorder(ctx, orderedIDs); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

// ReplaceImages sets a project's gallery.
func (s *Service) ReplaceImages(ctx context.Context, projectID uuid.UUID, images []domain.ProjectImage) error {
	for i := range images {
		// The schema CHECKs that alt is non-blank, so an empty one is a 500 from
		// Postgres unless it is caught here — and a named field error is what the
		// form can actually display next to the offending row.
		if strings.TrimSpace(images[i].Alt) == "" {
			return domain.NewValidationError(domain.FieldError{
				Field:   fmt.Sprintf("images.%d.alt", i),
				Message: "is required, so the gallery is usable without images",
			})
		}
		images[i].ProjectID = projectID
		images[i].SortOrder = i
	}

	if err := s.repo.ReplaceImages(ctx, projectID, images); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

// invalidate bumps every family a project write can affect.
//
// Stats as well as projects: the profile page prints a published-project count,
// and publishing one without bumping stats leaves that number wrong for the whole
// TTL — a small error, on the page most likely to be looked at closely.
func (s *Service) invalidate(ctx context.Context) {
	cached.Invalidate(ctx, s.cache, s.log, cached.ResourceProjects, cached.ResourceStats)
}

// validateURL rejects anything that is not an absolute http(s) URL.
//
// The scheme check is the point. A stored `javascript:alert(1)` rendered into an
// href is stored XSS, and it reaches the public site through the most trusted
// path there is — a field an administrator typed.
func validateURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	lower := strings.ToLower(raw)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return errors.New("must be an absolute http:// or https:// URL")
	}
	if len(raw) > maxURLLen {
		return fmt.Errorf("must be at most %d characters", maxURLLen)
	}
	// A URL with a control character or a space is either a paste accident or an
	// attempt to smuggle a header; neither belongs in an href.
	if strings.ContainsAny(raw, " \t\r\n") {
		return errors.New("must not contain whitespace")
	}
	return nil
}

const maxURLLen = 500

// cleanStrings trims, drops blanks, and de-duplicates while preserving order.
func cleanStrings(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
	}
	return out
}

// cleanMetrics trims each metric's fields.
//
// It does NOT drop incomplete entries, and that is the deliberate half. An
// earlier version did, which made the validation above unreachable for the same
// case — and silently discarding a metric somebody typed is the worse of the two
// behaviours: they watch it save and then find it gone, with nothing to explain
// why. The validator refuses the write and names the index instead.
func cleanMetrics(in []domain.ProjectMetric) []domain.ProjectMetric {
	out := make([]domain.ProjectMetric, 0, len(in))
	for _, m := range in {
		m.Label = strings.TrimSpace(m.Label)
		m.Value = strings.TrimSpace(m.Value)
		m.Icon = strings.TrimSpace(m.Icon)
		out = append(out, m)
	}
	return out
}
