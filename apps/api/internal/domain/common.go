package domain

import (
	"time"

	"github.com/google/uuid"
)

// NewID returns a UUIDv7 — time-ordered, so B-tree inserts land at the right edge
// of the index instead of scattering across it the way v4 does. On a table that
// only ever grows this is the difference between appending to one hot page and
// dirtying pages all over the index.
//
// uuid.NewV7 can only fail if the entropy source does, which on any supported
// platform means the process is already unrecoverable. Falling back to v4 keeps
// the signature clean without pretending the error is actionable.
func NewID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

// Timestamps is embedded in every persisted entity.
//
// DeletedAt is deliberately absent — soft delete is opt-in per entity, not
// universal. Applying it everywhere silently poisons unique indexes (a deleted
// row still occupies the slug) and every aggregate query (COUNT includes rows
// nobody can see). Only the entities that embed SoftDelete get it.
type Timestamps struct {
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SoftDelete is embedded only by entities where a human might want the row back:
// users, projects, blog posts, comments, media, messages.
//
// Not sessions (they expire), not analytics (append-only, dropped by partition),
// not roles/categories/tags/settings (referential integrity beats undo).
type SoftDelete struct {
	DeletedAt *time.Time
}

// IsDeleted reports whether the entity is soft-deleted.
func (s SoftDelete) IsDeleted() bool { return s.DeletedAt != nil }

// ---------------------------------------------------------------------------
// Status enums
//
// These are native Postgres ENUMs because the code branches on them. Changing
// the set is a migration plus a deploy — which is correct, since new code has to
// handle a new state anyway. Anything an admin edits at runtime (roles,
// categories, tags) is a lookup table instead.
// ---------------------------------------------------------------------------

// ProjectStatus is the publication state of a portfolio project.
type ProjectStatus string

const (
	ProjectDraft     ProjectStatus = "draft"
	ProjectPublished ProjectStatus = "published"
	ProjectArchived  ProjectStatus = "archived"
)

// Valid reports whether s is a known status. Used to reject a bad value at the
// transport boundary before it reaches SQL, where it would fail as an opaque
// driver error instead of a clean 400.
func (s ProjectStatus) Valid() bool {
	switch s {
	case ProjectDraft, ProjectPublished, ProjectArchived:
		return true
	}
	return false
}

// PostStatus is the publication state of a blog post. Unlike projects it has a
// scheduled state, since posts are written ahead of time.
type PostStatus string

const (
	PostDraft     PostStatus = "draft"
	PostScheduled PostStatus = "scheduled"
	PostPublished PostStatus = "published"
	PostArchived  PostStatus = "archived"
)

func (s PostStatus) Valid() bool {
	switch s {
	case PostDraft, PostScheduled, PostPublished, PostArchived:
		return true
	}
	return false
}

// CommentStatus tracks moderation. Comments arrive pending and are never public
// until approved — the default has to be the safe one.
type CommentStatus string

const (
	CommentPending  CommentStatus = "pending"
	CommentApproved CommentStatus = "approved"
	CommentSpam     CommentStatus = "spam"
	CommentRejected CommentStatus = "rejected"
)

func (s CommentStatus) Valid() bool {
	switch s {
	case CommentPending, CommentApproved, CommentSpam, CommentRejected:
		return true
	}
	return false
}

// MessageStatus is the triage state of a contact-form submission.
type MessageStatus string

const (
	MessageNew      MessageStatus = "new"
	MessageRead     MessageStatus = "read"
	MessageReplied  MessageStatus = "replied"
	MessageSpam     MessageStatus = "spam"
	MessageArchived MessageStatus = "archived"
)

func (s MessageStatus) Valid() bool {
	switch s {
	case MessageNew, MessageRead, MessageReplied, MessageSpam, MessageArchived:
		return true
	}
	return false
}

// MediaKind is the broad category of an uploaded asset, derived from its MIME
// type at upload rather than trusted from the client.
type MediaKind string

const (
	MediaImage    MediaKind = "image"
	MediaVideo    MediaKind = "video"
	MediaDocument MediaKind = "document"
	MediaOther    MediaKind = "other"
)

func (k MediaKind) Valid() bool {
	switch k {
	case MediaImage, MediaVideo, MediaDocument, MediaOther:
		return true
	}
	return false
}

// CategoryKind scopes a category to one content type, so the projects and blog
// taxonomies can share a table without their names colliding.
type CategoryKind string

const (
	CategoryProject CategoryKind = "project"
	CategoryBlog    CategoryKind = "blog"
)

func (k CategoryKind) Valid() bool {
	switch k {
	case CategoryProject, CategoryBlog:
		return true
	}
	return false
}
