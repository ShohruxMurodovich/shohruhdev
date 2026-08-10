package domain

import (
	"time"

	"github.com/google/uuid"
)

// ContentFormat distinguishes how a post body must be rendered — and this is a
// security boundary, not a formatting preference.
//
// MDX compiles to JavaScript. Rendering MDX that came out of a database is remote
// code execution: anything that can write a row can execute code in every
// visitor's browser. So MDX is only ever allowed for posts whose source is a
// git-reviewed file, and database-authored posts are Markdown-only, run through a
// sanitising rehype chain with no JSX evaluation.
type ContentFormat string

const (
	// FormatMarkdown is safe for untrusted-origin content. Sanitised, no JSX.
	FormatMarkdown ContentFormat = "markdown"
	// FormatMDX permits JSX and is valid ONLY for file-sourced posts.
	FormatMDX ContentFormat = "mdx"
)

func (f ContentFormat) Valid() bool {
	return f == FormatMarkdown || f == FormatMDX
}

// ContentSource records where a post came from, which determines whether MDX is
// permissible.
type ContentSource string

const (
	// SourceDatabase is authored in the admin panel. Markdown only.
	SourceDatabase ContentSource = "database"
	// SourceFile is a git-tracked .mdx file, reviewed before merge.
	SourceFile ContentSource = "file"
)

func (s ContentSource) Valid() bool {
	return s == SourceDatabase || s == SourceFile
}

// BlogPost is one article.
type BlogPost struct {
	ID      uuid.UUID
	Slug    string
	Title   string
	Excerpt string

	// Body is Markdown or MDX per Format. Never rendered without consulting
	// Format and Source first.
	Body string

	Format ContentFormat
	Source ContentSource

	// FilePath is set only when Source is SourceFile.
	FilePath string

	AuthorID *uuid.UUID
	Author   *User

	CategoryID *uuid.UUID
	Category   *Category
	Tags       []BlogTag

	CoverImageID *uuid.UUID
	CoverImage   *Media

	Status PostStatus

	// PublishedAt is when it went (or will go) live. A scheduled post has a
	// future value here; the publish job compares against now().
	PublishedAt *time.Time

	// ReadingMinutes is computed on save rather than per request — it never
	// changes between writes, so recomputing it on every read is waste.
	ReadingMinutes int

	ViewCount    int64
	CommentCount int
	Featured     bool

	MetaTitle       string
	MetaDescription string

	Timestamps
	SoftDelete
}

// IsPublic reports whether the post may be served to an anonymous visitor.
// A scheduled post whose time has not arrived is not public, which is the whole
// point of the scheduled state.
func (p BlogPost) IsPublic(now time.Time) bool {
	if p.IsDeleted() || p.Status == PostDraft || p.Status == PostArchived {
		return false
	}
	if p.PublishedAt == nil {
		return false
	}
	return !p.PublishedAt.After(now)
}

// AllowsMDX reports whether this post may be compiled as MDX. The check is
// deliberately conservative: both the format and the source must agree, so a
// database row that sets format="mdx" still cannot execute.
func (p BlogPost) AllowsMDX() bool {
	return p.Format == FormatMDX && p.Source == SourceFile
}

// SEOTitle returns the meta title, falling back to the post title.
func (p BlogPost) SEOTitle() string {
	if p.MetaTitle != "" {
		return p.MetaTitle
	}
	return p.Title
}

// SEODescription returns the meta description, falling back to the excerpt.
func (p BlogPost) SEODescription() string {
	if p.MetaDescription != "" {
		return p.MetaDescription
	}
	return p.Excerpt
}

// BlogTag is a free-form label. A lookup table, not an enum, because tags are
// created constantly and a migration per tag would be absurd.
type BlogTag struct {
	ID    uuid.UUID
	Slug  string
	Name  string
	Color string
	// PostCount is denormalised for tag-cloud rendering, maintained by trigger.
	PostCount int
	Timestamps
}

// Category is a taxonomy node, scoped by Kind so projects and posts can share
// the table without name collisions.
type Category struct {
	ID          uuid.UUID
	Slug        string
	Name        string
	Description string
	Kind        CategoryKind
	Icon        string
	SortOrder   int
	ItemCount   int
	Timestamps
}

// Comment is a reader response, always moderated before it becomes visible.
type Comment struct {
	ID     uuid.UUID
	PostID uuid.UUID

	// ParentID threads a reply. One level of nesting only — deeper threading
	// is unreadable on mobile and invites moderation problems.
	ParentID *uuid.UUID
	Replies  []Comment

	// AuthorID is set when a logged-in user comments; otherwise the guest
	// name/email fields carry the identity.
	AuthorID   *uuid.UUID
	Author     *User
	GuestName  string
	GuestEmail string
	GuestSite  string

	Body   string
	Status CommentStatus

	// IPHash and UserAgent support spam triage. The IP is hashed, not stored:
	// moderation needs to recognise a repeat offender, not to know an address.
	IPHash    string
	UserAgent string

	Timestamps
	SoftDelete
}

// IsPublic reports whether the comment may be rendered.
func (c Comment) IsPublic() bool {
	return c.Status == CommentApproved && !c.IsDeleted()
}

// DisplayName returns the name to render, preferring the account name.
func (c Comment) DisplayName() string {
	if c.Author != nil && c.Author.Name != "" {
		return c.Author.Name
	}
	if c.GuestName != "" {
		return c.GuestName
	}
	return "Anonymous"
}

// BlogFilter narrows a post list query.
type BlogFilter struct {
	Status       PostStatus
	CategoryID   *uuid.UUID
	CategorySlug string
	TagSlugs     []string
	AuthorID     *uuid.UUID
	Featured     *bool
	// Search is a substring match for the admin list. The public search goes
	// through the generated tsvector instead — stemmed and ranked, which is
	// right for a reader and wrong for an editor looking for a known title.
	Search         string
	IncludeDeleted bool
	// PublishedBefore bounds scheduled posts out of public listings.
	PublishedBefore *time.Time
}

// BlogSortColumns is the `?sort=` allowlist for posts.
var BlogSortColumns = map[string]string{
	"published_at": "published_at",
	"created_at":   "created_at",
	"updated_at":   "updated_at",
	"title":        "title",
	"views":        "view_count",
	"reading_time": "reading_minutes",
}
