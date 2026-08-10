package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// ---------------------------------------------------------------------------
// blog_tags
// ---------------------------------------------------------------------------

// BlogTag is the blog_tags row.
type BlogTag struct {
	ID    uuid.UUID `gorm:"column:id;primaryKey"`
	Slug  string    `gorm:"column:slug"`
	Name  string    `gorm:"column:name"`
	Color string    `gorm:"column:color"`

	// PostCount is maintained by trg_blog_post_tags_count, so it is read-only
	// here. Marking it `->` means a stale in-memory tag cannot overwrite a count
	// the database just recalculated.
	PostCount int `gorm:"column:post_count;->"`

	Timestamps
}

func (BlogTag) TableName() string { return "blog_tags" }

// ToDomain converts the row to a domain entity.
func (t BlogTag) ToDomain() domain.BlogTag {
	return domain.BlogTag{
		ID:        t.ID,
		Slug:      t.Slug,
		Name:      t.Name,
		Color:     t.Color,
		PostCount: t.PostCount,
		Timestamps: domain.Timestamps{
			CreatedAt: t.CreatedAt,
			UpdatedAt: t.UpdatedAt,
		},
	}
}

// BlogTagFromDomain converts a domain entity to a row.
func BlogTagFromDomain(t domain.BlogTag) BlogTag {
	return BlogTag{
		ID:    t.ID,
		Slug:  t.Slug,
		Name:  t.Name,
		Color: t.Color,
	}
}

// ---------------------------------------------------------------------------
// blog_posts
// ---------------------------------------------------------------------------

// BlogPost is the blog_posts row.
//
// search_vector is deliberately absent, for the same reason as on Project: it is
// GENERATED ALWAYS, Postgres rejects any write that names it, and GORM names every
// mapped field on write.
//
// There is no Author association. The users table exists but has no GORM model
// yet — accounts arrive with the admin panel in Phase 6 — and writing a User model
// that nothing can exercise would be a guess rather than a mapping. AuthorID is
// mapped so the column round-trips; the DTO layer resolves the display author from
// site settings while every seeded post is author-less.
type BlogPost struct {
	ID      uuid.UUID `gorm:"column:id;primaryKey"`
	Slug    string    `gorm:"column:slug"`
	Title   string    `gorm:"column:title"`
	Excerpt string    `gorm:"column:excerpt"`
	Body    string    `gorm:"column:body"`

	Format   string `gorm:"column:format"`
	Source   string `gorm:"column:source"`
	FilePath string `gorm:"column:file_path"`

	AuthorID *uuid.UUID `gorm:"column:author_id"`

	CategoryID *uuid.UUID `gorm:"column:category_id"`
	Category   *Category  `gorm:"foreignKey:CategoryID;references:ID"`

	// The join table carries no columns of its own, so many2many is exactly right
	// here. joinForeignKey/joinReferences are spelled out because GORM would
	// otherwise derive `blog_post_id` and `blog_tag_id` from the struct names,
	// and the migration calls them post_id and tag_id.
	Tags []BlogTag `gorm:"many2many:blog_post_tags;joinForeignKey:post_id;joinReferences:tag_id"`

	CoverImageID *uuid.UUID `gorm:"column:cover_image_id"`
	CoverImage   *Media     `gorm:"foreignKey:CoverImageID;references:ID"`

	Status      string     `gorm:"column:status"`
	PublishedAt *time.Time `gorm:"column:published_at"`

	ReadingMinutes int   `gorm:"column:reading_minutes"`
	ViewCount      int64 `gorm:"column:view_count"`

	// CommentCount is maintained by trg_comments_count. Read-only for the same
	// reason as BlogTag.PostCount.
	CommentCount int `gorm:"column:comment_count;->"`

	Featured bool `gorm:"column:featured"`

	MetaTitle       string `gorm:"column:meta_title"`
	MetaDescription string `gorm:"column:meta_description"`

	Timestamps
	SoftDelete
}

func (BlogPost) TableName() string { return "blog_posts" }

// ToDomain converts the row to a domain entity.
func (p BlogPost) ToDomain() domain.BlogPost {
	out := domain.BlogPost{
		ID:              p.ID,
		Slug:            p.Slug,
		Title:           p.Title,
		Excerpt:         p.Excerpt,
		Body:            p.Body,
		Format:          domain.ContentFormat(p.Format),
		Source:          domain.ContentSource(p.Source),
		FilePath:        p.FilePath,
		AuthorID:        p.AuthorID,
		CategoryID:      p.CategoryID,
		CoverImageID:    p.CoverImageID,
		Status:          domain.PostStatus(p.Status),
		PublishedAt:     p.PublishedAt,
		ReadingMinutes:  p.ReadingMinutes,
		ViewCount:       p.ViewCount,
		CommentCount:    p.CommentCount,
		Featured:        p.Featured,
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
	if len(p.Tags) > 0 {
		out.Tags = make([]domain.BlogTag, 0, len(p.Tags))
		for _, t := range p.Tags {
			out.Tags = append(out.Tags, t.ToDomain())
		}
	}
	return out
}

// BlogPostFromDomain converts a domain entity to a row.
//
// Associations are not copied, for the same reason as ProjectFromDomain: GORM
// would upsert them alongside the parent, so saving a post that was loaded with its
// tags preloaded would rewrite those tag rows. Tags are replaced through
// ReplaceTags, which owns the join table.
func BlogPostFromDomain(p domain.BlogPost) BlogPost {
	return BlogPost{
		ID:              p.ID,
		Slug:            p.Slug,
		Title:           p.Title,
		Excerpt:         p.Excerpt,
		Body:            p.Body,
		Format:          string(p.Format),
		Source:          string(p.Source),
		FilePath:        p.FilePath,
		AuthorID:        p.AuthorID,
		CategoryID:      p.CategoryID,
		CoverImageID:    p.CoverImageID,
		Status:          string(p.Status),
		PublishedAt:     p.PublishedAt,
		ReadingMinutes:  p.ReadingMinutes,
		ViewCount:       p.ViewCount,
		Featured:        p.Featured,
		MetaTitle:       p.MetaTitle,
		MetaDescription: p.MetaDescription,
		SoftDelete:      SoftDelete{DeletedAt: deletedAt(p.DeletedAt)},
	}
}

// ---------------------------------------------------------------------------
// comments
// ---------------------------------------------------------------------------

// Comment is the comments row.
type Comment struct {
	ID     uuid.UUID `gorm:"column:id;primaryKey"`
	PostID uuid.UUID `gorm:"column:post_id"`

	ParentID *uuid.UUID `gorm:"column:parent_id"`

	AuthorID   *uuid.UUID `gorm:"column:author_id"`
	GuestName  string     `gorm:"column:guest_name"`
	GuestEmail string     `gorm:"column:guest_email"`
	GuestSite  string     `gorm:"column:guest_site"`

	Body   string `gorm:"column:body"`
	Status string `gorm:"column:status"`

	IPHash    string `gorm:"column:ip_hash"`
	UserAgent string `gorm:"column:user_agent"`

	Timestamps
	SoftDelete
}

func (Comment) TableName() string { return "comments" }

// ToDomain converts the row to a domain entity.
//
// Replies are not populated here. Threading is assembled in the repository from a
// single flat query — a GORM self-referential preload would issue one query per
// parent, which is the N+1 this exists to avoid.
func (c Comment) ToDomain() domain.Comment {
	return domain.Comment{
		ID:         c.ID,
		PostID:     c.PostID,
		ParentID:   c.ParentID,
		AuthorID:   c.AuthorID,
		GuestName:  c.GuestName,
		GuestEmail: c.GuestEmail,
		GuestSite:  c.GuestSite,
		Body:       c.Body,
		Status:     domain.CommentStatus(c.Status),
		IPHash:     c.IPHash,
		UserAgent:  c.UserAgent,
		Timestamps: domain.Timestamps{
			CreatedAt: c.CreatedAt,
			UpdatedAt: c.UpdatedAt,
		},
		SoftDelete: domain.SoftDelete{DeletedAt: timePtr(c.DeletedAt)},
	}
}

// CommentFromDomain converts a domain entity to a row.
func CommentFromDomain(c domain.Comment) Comment {
	return Comment{
		ID:         c.ID,
		PostID:     c.PostID,
		ParentID:   c.ParentID,
		AuthorID:   c.AuthorID,
		GuestName:  c.GuestName,
		GuestEmail: c.GuestEmail,
		GuestSite:  c.GuestSite,
		Body:       c.Body,
		Status:     string(c.Status),
		IPHash:     c.IPHash,
		UserAgent:  c.UserAgent,
		SoftDelete: SoftDelete{DeletedAt: deletedAt(c.DeletedAt)},
	}
}
