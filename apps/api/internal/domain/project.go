package domain

import (
	"time"

	"github.com/google/uuid"
)

// Project is one portfolio entry.
//
// The field set follows the case-study structure the site renders: problem →
// solution → challenges → outcome, with metrics. That shape exists because a
// project card that only lists a tech stack tells a reader nothing about whether
// the person can actually build something.
type Project struct {
	ID    uuid.UUID
	Slug  string
	Title string

	// Summary is the card-level one-liner. Kept short deliberately — it has to
	// survive a two-line clamp on mobile.
	Summary string

	// Problem, Solution and Challenges are the case-study body, Markdown.
	Problem    string
	Solution   string
	Challenges string

	// Architecture is an optional prose or Mermaid description of the design.
	Architecture string

	// Role is what Shohrux actually did — "Sole architect", "Team Lead".
	// Distinct from the job title, since one role can span several projects.
	Role string

	Company   string
	TechStack []string

	// Metrics are the outcome numbers, e.g. "10,000+ concurrent exam sessions".
	// These come from the résumé and are the most credible thing on a card, so
	// they are first-class rather than buried in prose.
	Metrics []ProjectMetric

	CategoryID *uuid.UUID
	Category   *Category

	// Links. All optional: several of these systems are internal and have no
	// public URL, which is normal and must render cleanly rather than as a
	// dead button.
	RepoURL      string
	LiveURL      string
	CaseStudyURL string

	CoverImageID *uuid.UUID
	CoverImage   *Media
	Images       []ProjectImage

	Status   ProjectStatus
	Featured bool

	// SortOrder drives manual ordering in the admin. Lower sorts first.
	SortOrder int

	// StartedAt/EndedAt describe the work, not the row. EndedAt is nil for
	// ongoing work.
	StartedAt *time.Time
	EndedAt   *time.Time

	ViewCount int64

	// SEO overrides. Empty means derive from Title/Summary.
	MetaTitle       string
	MetaDescription string

	Timestamps
	SoftDelete
}

// ProjectMetric is one headline outcome number.
type ProjectMetric struct {
	Label string `json:"label"`
	Value string `json:"value"`
	// Icon is an optional lucide icon name.
	Icon string `json:"icon,omitempty"`
}

// ProjectImage is a screenshot or diagram attached to a project.
type ProjectImage struct {
	ID        uuid.UUID
	ProjectID uuid.UUID
	MediaID   uuid.UUID
	Media     *Media
	Caption   string
	// Alt is required for accessibility. Enforced at the transport boundary:
	// an image without alt text fails validation rather than shipping.
	Alt       string
	SortOrder int
	Timestamps
}

// IsPublic reports whether this project may be served to an unauthenticated
// visitor.
func (p Project) IsPublic() bool {
	return p.Status == ProjectPublished && !p.IsDeleted()
}

// IsOngoing reports whether the work has no end date.
func (p Project) IsOngoing() bool { return p.EndedAt == nil }

// HasLinks reports whether any external link exists, so the UI can drop the
// button row entirely rather than render an empty one.
func (p Project) HasLinks() bool {
	return p.RepoURL != "" || p.LiveURL != "" || p.CaseStudyURL != ""
}

// SEOTitle returns the meta title, falling back to the project title.
func (p Project) SEOTitle() string {
	if p.MetaTitle != "" {
		return p.MetaTitle
	}
	return p.Title
}

// SEODescription returns the meta description, falling back to the summary.
func (p Project) SEODescription() string {
	if p.MetaDescription != "" {
		return p.MetaDescription
	}
	return p.Summary
}

// ProjectFilter narrows a project list query.
type ProjectFilter struct {
	// Status empty means "no status filter". Public endpoints always set this
	// to ProjectPublished rather than relying on a caller to remember.
	Status     ProjectStatus
	CategoryID *uuid.UUID
	// CategorySlug is the query-string-friendly alternative to CategoryID.
	CategorySlug string
	Tech         []string
	Featured     *bool
	// Search is a substring match over the admin-facing text fields. Admin-only:
	// the public list has categories and tech chips, which are indexable and
	// linkable, where a free-text box over unpublished drafts is neither.
	Search string
	// IncludeDeleted is admin-only. Public paths must never set it.
	IncludeDeleted bool
}

// ProjectSortColumns is the allowlist for `?sort=`. Anything absent is rejected
// as a validation error rather than passed to SQL — this map is the only reason
// the sort parameter cannot be an injection vector.
var ProjectSortColumns = map[string]string{
	"created_at": "created_at",
	"updated_at": "updated_at",
	"title":      "title",
	"started_at": "started_at",
	"views":      "view_count",
	"order":      "sort_order",
}
