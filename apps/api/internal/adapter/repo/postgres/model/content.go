package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// ---------------------------------------------------------------------------
// media
// ---------------------------------------------------------------------------

// Media is the media row.
type Media struct {
	ID     uuid.UUID `gorm:"column:id;primaryKey"`
	Key    string    `gorm:"column:key"`
	Bucket string    `gorm:"column:bucket"`

	OriginalName string `gorm:"column:original_name"`
	MimeType     string `gorm:"column:mime_type"`
	Kind         string `gorm:"column:kind"`
	SizeBytes    int64  `gorm:"column:size_bytes"`

	Width  int `gorm:"column:width"`
	Height int `gorm:"column:height"`

	Alt     string `gorm:"column:alt"`
	Caption string `gorm:"column:caption"`

	BlurDataURL string `gorm:"column:blur_data_url"`
	Checksum    string `gorm:"column:checksum"`

	UploadedByID *uuid.UUID `gorm:"column:uploaded_by_id"`

	Timestamps
	SoftDelete
}

// TableName pins the table. GORM's pluraliser would get these right most of the
// time, and "most of the time" is not a schema contract — `media` would become
// `medias` and `education` would become `educations`.
func (Media) TableName() string { return "media" }

// ToDomain converts the row to a domain entity.
func (m Media) ToDomain() domain.Media {
	return domain.Media{
		ID:           m.ID,
		Key:          m.Key,
		Bucket:       m.Bucket,
		OriginalName: m.OriginalName,
		MimeType:     m.MimeType,
		Kind:         domain.MediaKind(m.Kind),
		SizeBytes:    m.SizeBytes,
		Width:        m.Width,
		Height:       m.Height,
		Alt:          m.Alt,
		Caption:      m.Caption,
		BlurDataURL:  m.BlurDataURL,
		Checksum:     m.Checksum,
		UploadedByID: m.UploadedByID,
		Timestamps: domain.Timestamps{
			CreatedAt: m.CreatedAt,
			UpdatedAt: m.UpdatedAt,
		},
		SoftDelete: domain.SoftDelete{DeletedAt: timePtr(m.DeletedAt)},
	}
}

// MediaFromDomain converts a domain entity to a row.
func MediaFromDomain(m domain.Media) Media {
	return Media{
		ID:           m.ID,
		Key:          m.Key,
		Bucket:       m.Bucket,
		OriginalName: m.OriginalName,
		MimeType:     m.MimeType,
		Kind:         string(m.Kind),
		SizeBytes:    m.SizeBytes,
		Width:        m.Width,
		Height:       m.Height,
		Alt:          m.Alt,
		Caption:      m.Caption,
		BlurDataURL:  m.BlurDataURL,
		Checksum:     m.Checksum,
		UploadedByID: m.UploadedByID,
		SoftDelete:   SoftDelete{DeletedAt: deletedAt(m.DeletedAt)},
	}
}

// ---------------------------------------------------------------------------
// categories
// ---------------------------------------------------------------------------

// Category is the categories row.
type Category struct {
	ID          uuid.UUID `gorm:"column:id;primaryKey"`
	Slug        string    `gorm:"column:slug"`
	Name        string    `gorm:"column:name"`
	Description string    `gorm:"column:description"`
	Kind        string    `gorm:"column:kind"`
	Icon        string    `gorm:"column:icon"`
	SortOrder   int       `gorm:"column:sort_order"`
	ItemCount   int       `gorm:"column:item_count"`
	Timestamps
}

func (Category) TableName() string { return "categories" }

// ToDomain converts the row to a domain entity.
func (c Category) ToDomain() domain.Category {
	return domain.Category{
		ID:          c.ID,
		Slug:        c.Slug,
		Name:        c.Name,
		Description: c.Description,
		Kind:        domain.CategoryKind(c.Kind),
		Icon:        c.Icon,
		SortOrder:   c.SortOrder,
		ItemCount:   c.ItemCount,
		Timestamps: domain.Timestamps{
			CreatedAt: c.CreatedAt,
			UpdatedAt: c.UpdatedAt,
		},
	}
}

// CategoryFromDomain converts a domain entity to a row.
func CategoryFromDomain(c domain.Category) Category {
	return Category{
		ID:          c.ID,
		Slug:        c.Slug,
		Name:        c.Name,
		Description: c.Description,
		Kind:        string(c.Kind),
		Icon:        c.Icon,
		SortOrder:   c.SortOrder,
		ItemCount:   c.ItemCount,
	}
}

// ---------------------------------------------------------------------------
// projects
// ---------------------------------------------------------------------------

// Project is the projects row.
//
// search_vector is deliberately absent. It is a GENERATED ALWAYS column, so
// Postgres rejects any INSERT or UPDATE that names it — and GORM names every
// mapped field on write. Omitting it from the struct is what keeps writes legal;
// the search repository reads it through raw SQL instead.
type Project struct {
	ID      uuid.UUID `gorm:"column:id;primaryKey"`
	Slug    string    `gorm:"column:slug"`
	Title   string    `gorm:"column:title"`
	Summary string    `gorm:"column:summary"`

	Problem      string `gorm:"column:problem"`
	Solution     string `gorm:"column:solution"`
	Challenges   string `gorm:"column:challenges"`
	Architecture string `gorm:"column:architecture"`

	Role    string `gorm:"column:role"`
	Company string `gorm:"column:company"`

	TechStack TextArray                          `gorm:"column:tech_stack;type:text[]"`
	Metrics   JSONColumn[[]domain.ProjectMetric] `gorm:"column:metrics;type:jsonb"`

	CategoryID *uuid.UUID `gorm:"column:category_id"`
	Category   *Category  `gorm:"foreignKey:CategoryID;references:ID"`

	RepoURL      string `gorm:"column:repo_url"`
	LiveURL      string `gorm:"column:live_url"`
	CaseStudyURL string `gorm:"column:case_study_url"`

	CoverImageID *uuid.UUID `gorm:"column:cover_image_id"`
	CoverImage   *Media     `gorm:"foreignKey:CoverImageID;references:ID"`

	Images []ProjectImage `gorm:"foreignKey:ProjectID;references:ID"`

	Status    string `gorm:"column:status"`
	Featured  bool   `gorm:"column:featured"`
	SortOrder int    `gorm:"column:sort_order"`

	StartedAt *time.Time `gorm:"column:started_at"`
	EndedAt   *time.Time `gorm:"column:ended_at"`

	ViewCount int64 `gorm:"column:view_count"`

	MetaTitle       string `gorm:"column:meta_title"`
	MetaDescription string `gorm:"column:meta_description"`

	Timestamps
	SoftDelete
}

func (Project) TableName() string { return "projects" }

// ToDomain converts the row to a domain entity.
func (p Project) ToDomain() domain.Project {
	out := domain.Project{
		ID:              p.ID,
		Slug:            p.Slug,
		Title:           p.Title,
		Summary:         p.Summary,
		Problem:         p.Problem,
		Solution:        p.Solution,
		Challenges:      p.Challenges,
		Architecture:    p.Architecture,
		Role:            p.Role,
		Company:         p.Company,
		TechStack:       []string(p.TechStack),
		Metrics:         p.Metrics.Data,
		CategoryID:      p.CategoryID,
		RepoURL:         p.RepoURL,
		LiveURL:         p.LiveURL,
		CaseStudyURL:    p.CaseStudyURL,
		CoverImageID:    p.CoverImageID,
		Status:          domain.ProjectStatus(p.Status),
		Featured:        p.Featured,
		SortOrder:       p.SortOrder,
		StartedAt:       p.StartedAt,
		EndedAt:         p.EndedAt,
		ViewCount:       p.ViewCount,
		MetaTitle:       p.MetaTitle,
		MetaDescription: p.MetaDescription,
		Timestamps: domain.Timestamps{
			CreatedAt: p.CreatedAt,
			UpdatedAt: p.UpdatedAt,
		},
		SoftDelete: domain.SoftDelete{DeletedAt: timePtr(p.DeletedAt)},
	}

	if p.Category != nil {
		c := p.Category.ToDomain()
		out.Category = &c
	}
	if p.CoverImage != nil {
		m := p.CoverImage.ToDomain()
		out.CoverImage = &m
	}
	if len(p.Images) > 0 {
		out.Images = make([]domain.ProjectImage, 0, len(p.Images))
		for _, img := range p.Images {
			out.Images = append(out.Images, img.ToDomain())
		}
	}
	return out
}

// ProjectFromDomain converts a domain entity to a row.
//
// Associations (Category, CoverImage, Images) are NOT copied. GORM would try to
// upsert them alongside the parent, so writing a project with a preloaded
// category attached would silently rewrite that category row too. Images are
// replaced through their own repository method.
func ProjectFromDomain(p domain.Project) Project {
	return Project{
		ID:              p.ID,
		Slug:            p.Slug,
		Title:           p.Title,
		Summary:         p.Summary,
		Problem:         p.Problem,
		Solution:        p.Solution,
		Challenges:      p.Challenges,
		Architecture:    p.Architecture,
		Role:            p.Role,
		Company:         p.Company,
		TechStack:       TextArray(p.TechStack),
		Metrics:         JSONColumn[[]domain.ProjectMetric]{Data: nonNilMetrics(p.Metrics)},
		CategoryID:      p.CategoryID,
		RepoURL:         p.RepoURL,
		LiveURL:         p.LiveURL,
		CaseStudyURL:    p.CaseStudyURL,
		CoverImageID:    p.CoverImageID,
		Status:          string(p.Status),
		Featured:        p.Featured,
		SortOrder:       p.SortOrder,
		StartedAt:       p.StartedAt,
		EndedAt:         p.EndedAt,
		ViewCount:       p.ViewCount,
		MetaTitle:       p.MetaTitle,
		MetaDescription: p.MetaDescription,
		SoftDelete:      SoftDelete{DeletedAt: deletedAt(p.DeletedAt)},
	}
}

// nonNilMetrics guarantees `[]` rather than `null` in the column, so the
// `jsonb_typeof(metrics) = 'array'` CHECK holds for a project with no metrics.
func nonNilMetrics(m []domain.ProjectMetric) []domain.ProjectMetric {
	if m == nil {
		return []domain.ProjectMetric{}
	}
	return m
}

// ProjectImage is the project_images row.
type ProjectImage struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	ProjectID uuid.UUID `gorm:"column:project_id"`
	MediaID   uuid.UUID `gorm:"column:media_id"`
	Media     *Media    `gorm:"foreignKey:MediaID;references:ID"`
	Caption   string    `gorm:"column:caption"`
	Alt       string    `gorm:"column:alt"`
	SortOrder int       `gorm:"column:sort_order"`
	Timestamps
}

func (ProjectImage) TableName() string { return "project_images" }

// ToDomain converts the row to a domain entity.
func (i ProjectImage) ToDomain() domain.ProjectImage {
	out := domain.ProjectImage{
		ID:        i.ID,
		ProjectID: i.ProjectID,
		MediaID:   i.MediaID,
		Caption:   i.Caption,
		Alt:       i.Alt,
		SortOrder: i.SortOrder,
		Timestamps: domain.Timestamps{
			CreatedAt: i.CreatedAt,
			UpdatedAt: i.UpdatedAt,
		},
	}
	if i.Media != nil {
		m := i.Media.ToDomain()
		out.Media = &m
	}
	return out
}

// ProjectImageFromDomain converts a domain entity to a row.
func ProjectImageFromDomain(i domain.ProjectImage) ProjectImage {
	return ProjectImage{
		ID:        i.ID,
		ProjectID: i.ProjectID,
		MediaID:   i.MediaID,
		Caption:   i.Caption,
		Alt:       i.Alt,
		SortOrder: i.SortOrder,
	}
}
