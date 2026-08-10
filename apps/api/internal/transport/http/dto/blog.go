package dto

import (
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/blog"
)

// Tag is a blog label.
type Tag struct {
	ID    string `json:"id"`
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Color string `json:"color,omitempty"`
	Count int    `json:"count"`
}

// TagFrom maps a domain entity.
func TagFrom(t domain.BlogTag) Tag {
	return Tag{
		ID:    t.ID.String(),
		Slug:  t.Slug,
		Name:  t.Name,
		Color: t.Color,
		Count: t.PostCount,
	}
}

// PostCard is the list-view shape.
//
// No body. A twenty-post listing would otherwise ship twenty full articles — the
// largest column in the schema — for cards that render an excerpt.
type PostCard struct {
	ID      string `json:"id"`
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Excerpt string `json:"excerpt"`

	Category   *Category `json:"category"`
	Tags       []Tag     `json:"tags"`
	CoverImage *Media    `json:"cover_image"`

	Featured bool `json:"featured"`

	ReadingMinutes int   `json:"reading_minutes"`
	ViewCount      int64 `json:"view_count"`
	CommentCount   int   `json:"comment_count"`

	// PublishedAt is a full timestamp rather than a Date, because a blog orders by
	// publication moment and two posts can share a day.
	PublishedAt string `json:"published_at"`
	UpdatedAt   string `json:"updated_at"`
}

// PostCardFrom maps a domain entity to the list shape.
func PostCardFrom(p domain.BlogPost, mediaBaseURL string) PostCard {
	tags := make([]Tag, 0, len(p.Tags))
	for _, t := range p.Tags {
		tags = append(tags, TagFrom(t))
	}

	return PostCard{
		ID:             p.ID.String(),
		Slug:           p.Slug,
		Title:          p.Title,
		Excerpt:        p.Excerpt,
		Category:       CategoryPtrFrom(p.Category),
		Tags:           tags,
		CoverImage:     MediaFrom(p.CoverImage, mediaBaseURL),
		Featured:       p.Featured,
		ReadingMinutes: p.ReadingMinutes,
		ViewCount:      p.ViewCount,
		CommentCount:   p.CommentCount,
		PublishedAt:    timestamp(p.PublishedAt),
		UpdatedAt:      p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// PostDetail is the article shape.
//
// THE BODY SPLIT HERE IS A SECURITY BOUNDARY, not a payload optimisation.
//
// MDX compiles to JavaScript, so rendering MDX that arrived over the network is
// remote code execution: anything able to write a row — a compromised admin
// session, an injection, a bad migration — would execute code in every visitor's
// browser. The database CHECK constraint already forbids format='mdx' with
// source='database', but a constraint only protects the combination it names, and
// `source='file', format='mdx', body='<script>'` satisfies it perfectly.
//
// So the wire shape removes the possibility rather than guarding it:
//
//   - source='database' → Body carries Markdown, FilePath is empty.
//   - source='file'     → FilePath names a git-tracked file, Body is EMPTY.
//
// A file-sourced article's text is never transmitted. The web app reads it from its
// own filesystem, which is the only content it has any reason to trust, and there
// is consequently no MDX string in any API response for a client to compile.
type PostDetail struct {
	PostCard

	// Format is "markdown" or "mdx". The client must consult it AND Source before
	// choosing a renderer.
	Format string `json:"format"`
	// Source is "database" or "file".
	Source string `json:"source"`

	// Body is the Markdown of a database-authored post. Empty for file-sourced
	// posts — see the type comment.
	Body string `json:"body,omitempty"`
	// FilePath is the repository-relative path of a file-sourced post's body.
	// Empty for database-authored posts.
	FilePath string `json:"file_path,omitempty"`

	MetaTitle       string `json:"meta_title"`
	MetaDescription string `json:"meta_description"`
}

// PostDetailFrom maps a domain entity to the article shape.
func PostDetailFrom(p domain.BlogPost, mediaBaseURL string) PostDetail {
	out := PostDetail{
		PostCard:        PostCardFrom(p, mediaBaseURL),
		Format:          string(p.Format),
		Source:          string(p.Source),
		MetaTitle:       p.SEOTitle(),
		MetaDescription: p.SEODescription(),
	}

	// The switch is exhaustive over the two known sources and defaults to sending
	// nothing. An unrecognised source — a value added to the enum without this
	// file being updated — must degrade to an empty body rather than falling
	// through to "send it and hope the client checks".
	switch p.Source {
	case domain.SourceDatabase:
		out.Body = p.Body
	case domain.SourceFile:
		out.FilePath = p.FilePath
	}
	return out
}

// BlogFilters is the filter-bar payload.
type BlogFilters struct {
	Categories []Category `json:"categories"`
	Tags       []Tag      `json:"tags"`
}

// BlogFiltersFrom maps the use-case result.
func BlogFiltersFrom(f *blog.Filters) BlogFilters {
	out := BlogFilters{
		Categories: make([]Category, 0, len(f.Categories)),
		Tags:       make([]Tag, 0, len(f.Tags)),
	}
	for _, c := range f.Categories {
		out.Categories = append(out.Categories, CategoryFrom(c))
	}
	for _, t := range f.Tags {
		out.Tags = append(out.Tags, TagFrom(t))
	}
	return out
}

// ---------------------------------------------------------------------------
// comments
// ---------------------------------------------------------------------------

// CommentRequest is the comment-form body.
//
// Plain strings with no validation tags, matching ContactRequest: the rules are
// business rules and live in the use case, not on the wire struct.
type CommentRequest struct {
	ParentID string `json:"parent_id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Website  string `json:"website"`
	Body     string `json:"body"`

	// Honeypot is a field no human sees. CSS hides it and a real browser leaves it
	// empty; a naive bot fills every input it finds.
	//
	// Named `subject` rather than `website` — the contact form's trap uses
	// `website`, but a comment form has a legitimate website field, and a honeypot
	// that collides with a real input rejects every commenter who fills it in. A
	// comment has no subject, so the field is both invisible and plausible.
	Honeypot string `json:"subject"`
}

// Comment is one public comment.
//
// The email, IP hash and user agent are absent by construction rather than by an
// omitempty. They exist for moderation, and a public shape that carries them is one
// refactor away from rendering a commenter's address on a page.
type Comment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Website is the commenter's self-declared URL, already validated to be http or
	// https by the use case, so the client can render it as an href without
	// re-checking the scheme.
	Website string `json:"website,omitempty"`
	Body    string `json:"body"`

	CreatedAt string    `json:"created_at"`
	Replies   []Comment `json:"replies"`
}

// CommentFrom maps a domain entity, including one level of replies.
func CommentFrom(c domain.Comment) Comment {
	out := Comment{
		ID:        c.ID.String(),
		Name:      c.DisplayName(),
		Website:   c.GuestSite,
		Body:      c.Body,
		CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
		Replies:   make([]Comment, 0, len(c.Replies)),
	}
	for _, reply := range c.Replies {
		// One level only. Replies of replies are impossible — the use case rejects
		// them — so this recursion is bounded at depth two by construction.
		out.Replies = append(out.Replies, CommentFrom(reply))
	}
	return out
}

// CommentThread is a post's full public discussion.
type CommentThread struct {
	Comments []Comment `json:"comments"`
	// Total counts replies as well as roots, which is the number a heading like
	// "12 comments" should show.
	Total int `json:"total"`
	// Enabled reports whether new comments are being accepted, so the client hides
	// the form rather than offering a box that will refuse what is typed into it.
	Enabled bool `json:"enabled"`
}

// CommentThreadFrom maps a thread.
func CommentThreadFrom(roots []domain.Comment, enabled bool) CommentThread {
	out := CommentThread{
		Comments: make([]Comment, 0, len(roots)),
		Enabled:  enabled,
	}
	for _, c := range roots {
		out.Comments = append(out.Comments, CommentFrom(c))
		out.Total += 1 + len(c.Replies)
	}
	return out
}

// CommentAccepted is the submission response.
//
// It returns a status and a human-readable message rather than the comment itself.
// The comment is pending, so echoing it back invites a client to render it as
// though it were live — and the whole point of moderation is that it is not.
type CommentAccepted struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// timestamp formats an optional time as RFC3339, or "" when absent.
func timestamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
