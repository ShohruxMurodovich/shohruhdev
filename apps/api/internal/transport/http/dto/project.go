package dto

import (
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/project"
)

// ProjectMetric is one headline outcome number.
type ProjectMetric struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Icon  string `json:"icon,omitempty"`
}

// ProjectCard is the list-view shape.
//
// Deliberately smaller than ProjectDetail. A listing of twenty projects would
// otherwise ship twenty case-study bodies — several hundred kilobytes of Markdown
// that the cards never render — and the payload would dominate the page's transfer
// size.
type ProjectCard struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Summary string `json:"summary"`

	Role    string `json:"role,omitempty"`
	Company string `json:"company,omitempty"`

	TechStack []string        `json:"tech_stack"`
	Metrics   []ProjectMetric `json:"metrics"`

	Category   *Category `json:"category"`
	CoverImage *Media    `json:"cover_image"`

	RepoURL      string `json:"repo_url,omitempty"`
	LiveURL      string `json:"live_url,omitempty"`
	CaseStudyURL string `json:"case_study_url,omitempty"`

	Featured bool `json:"featured"`

	StartedAt *Date `json:"started_at"`
	EndedAt   *Date `json:"ended_at"`
	// Ongoing is derived rather than left to the client. "ended_at is null means
	// current" is a rule every consumer would otherwise have to know and get right.
	Ongoing bool `json:"ongoing"`

	ViewCount int64  `json:"view_count"`
	UpdatedAt string `json:"updated_at"`
}

// ProjectCardFrom maps a domain entity to the list shape.
func ProjectCardFrom(p domain.Project, mediaBaseURL string) ProjectCard {
	return ProjectCard{
		ID:           p.ID.String(),
		Slug:         p.Slug,
		Title:        p.Title,
		Summary:      p.Summary,
		Role:         p.Role,
		Company:      p.Company,
		TechStack:    nonNilStrings(p.TechStack),
		Metrics:      metricsFrom(p.Metrics),
		Category:     CategoryPtrFrom(p.Category),
		CoverImage:   MediaFrom(p.CoverImage, mediaBaseURL),
		RepoURL:      p.RepoURL,
		LiveURL:      p.LiveURL,
		CaseStudyURL: p.CaseStudyURL,
		Featured:     p.Featured,
		StartedAt:    DatePtrFrom(p.StartedAt),
		EndedAt:      DatePtrFrom(p.EndedAt),
		Ongoing:      p.IsOngoing(),
		ViewCount:    p.ViewCount,
		UpdatedAt:    p.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

// ProjectImage is one gallery entry.
type ProjectImage struct {
	Media   *Media `json:"media"`
	Caption string `json:"caption,omitempty"`
	Alt     string `json:"alt"`
}

// ProjectDetail is the case-study shape.
type ProjectDetail struct {
	ProjectCard

	// Case-study body, Markdown. Rendered client-side through a sanitising
	// pipeline — these fields are database-authored, so they are Markdown only and
	// never MDX. MDX from a database is remote code execution.
	Problem      string `json:"problem,omitempty"`
	Solution     string `json:"solution,omitempty"`
	Challenges   string `json:"challenges,omitempty"`
	Architecture string `json:"architecture,omitempty"`

	Images []ProjectImage `json:"images"`

	// SEO values, already resolved to their fallbacks so the client renders what
	// it is given rather than reimplementing the fallback rule.
	MetaTitle       string `json:"meta_title"`
	MetaDescription string `json:"meta_description"`
}

// ProjectDetailFrom maps a domain entity to the detail shape.
func ProjectDetailFrom(p domain.Project, mediaBaseURL string) ProjectDetail {
	images := make([]ProjectImage, 0, len(p.Images))
	for _, img := range p.Images {
		images = append(images, ProjectImage{
			Media:   MediaFrom(img.Media, mediaBaseURL),
			Caption: img.Caption,
			Alt:     img.Alt,
		})
	}

	return ProjectDetail{
		ProjectCard:     ProjectCardFrom(p, mediaBaseURL),
		Problem:         p.Problem,
		Solution:        p.Solution,
		Challenges:      p.Challenges,
		Architecture:    p.Architecture,
		Images:          images,
		MetaTitle:       p.SEOTitle(),
		MetaDescription: p.SEODescription(),
	}
}

// ProjectFilters is the filter-bar payload.
type ProjectFilters struct {
	Categories []Category `json:"categories"`
	Tech       []string   `json:"tech"`
}

// ProjectFiltersFrom maps the use-case result.
func ProjectFiltersFrom(f *project.Filters) ProjectFilters {
	out := ProjectFilters{
		Categories: make([]Category, 0, len(f.Categories)),
		Tech:       nonNilStrings(f.Tech),
	}
	for _, c := range f.Categories {
		out.Categories = append(out.Categories, CategoryFrom(c))
	}
	return out
}

func metricsFrom(metrics []domain.ProjectMetric) []ProjectMetric {
	out := make([]ProjectMetric, 0, len(metrics))
	for _, m := range metrics {
		out = append(out, ProjectMetric{Label: m.Label, Value: m.Value, Icon: m.Icon})
	}
	return out
}
