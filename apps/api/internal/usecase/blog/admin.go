package blog

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/cached"
)

/*
Admin writes for the blog.

── THE ONE RULE THAT MATTERS HERE ──

Posts written in the ADMIN are Markdown, never MDX. MDX compiles to JavaScript,
so rendering MDX that came out of a database is remote code execution with extra
steps — and it does not matter that only an administrator can write it, because
"only an administrator" includes anybody who ever gets an administrator's session.

File-sourced posts are the ones allowed to be MDX: they live in the repository,
they go through review, and they are deployed rather than saved. That distinction
is enforced in three independent places — domain.AllowsMDX requires format AND
source to agree, the DTO refuses to transmit a file-sourced body at all, and this
file refuses to let the admin set either field.
*/

// AdminListQuery is a list request from the panel.
type AdminListQuery struct {
	Page    int
	PerPage int
	Sort    string
	// Status empty means every status — drafts and scheduled posts included,
	// which is the whole reason this is separate from the public list.
	Status         domain.PostStatus
	Category       string
	Tag            string
	Search         string
	Featured       *bool
	IncludeDeleted bool
}

// AdminList returns a page across every status.
//
// Uncached, like every admin read: the panel must reflect a save immediately.
func (s *Service) AdminList(ctx context.Context, q AdminListQuery) (domain.Page[domain.BlogPost], error) {
	var zero domain.Page[domain.BlogPost]

	page := domain.NewPageRequest(q.Page, q.PerPage)
	if q.Sort != "" {
		fields, unknown := domain.ParseSort(q.Sort, domain.BlogSortColumns)
		if len(unknown) > 0 {
			return zero, domain.NewValidationError(domain.FieldError{
				Field: "sort",
				Message: fmt.Sprintf("unknown sort field(s): %s",
					strings.Join(unknown, ", ")),
			})
		}
		page.Sort = fields
	}
	if len(page.Sort) == 0 {
		page.Sort = []domain.SortField{{Column: "updated_at", Desc: true}}
	}

	if q.Status != "" && !q.Status.Valid() {
		return zero, domain.NewValidationError(domain.FieldError{
			Field: "status", Message: "must be one of draft, scheduled, published, archived",
		})
	}

	f := domain.BlogFilter{
		Status:         q.Status,
		CategorySlug:   q.Category,
		Search:         q.Search,
		Featured:       q.Featured,
		IncludeDeleted: q.IncludeDeleted,
		// PublishedBefore is deliberately UNSET. The public list uses it to hide
		// scheduled posts; the panel is where somebody goes to see what is
		// scheduled, so hiding them there would defeat the feature.
	}
	if q.Tag != "" {
		f.TagSlugs = []string{q.Tag}
	}
	return s.repo.List(ctx, f, page)
}

// ByID loads one post for editing.
func (s *Service) ByID(ctx context.Context, id uuid.UUID) (*domain.BlogPost, error) {
	return s.repo.ByID(ctx, id)
}

// WriteInput is a create or update from the panel.
//
// Note what is ABSENT: Format, Source and FilePath. They are not omitted by
// oversight — they are the fields that decide whether a body is compiled as
// JavaScript, and an admin-authored post is always Markdown from the database.
// Leaving them off the input type means no handler, present or future, can set
// them by accident.
type WriteInput struct {
	Slug    string
	Title   string
	Excerpt string
	Body    string

	CategoryID *uuid.UUID
	// TagNames are upserted by slug, so an editor can type a new tag inline
	// rather than creating it as a separate step first.
	TagNames []string

	CoverImageID *uuid.UUID

	Status      domain.PostStatus
	PublishedAt *time.Time
	Featured    bool

	MetaTitle       string
	MetaDescription string
}

// Create adds a post.
func (s *Service) Create(ctx context.Context, in WriteInput, authorID uuid.UUID) (*domain.BlogPost, error) {
	post, err := s.build(domain.BlogPost{}, in)
	if err != nil {
		return nil, err
	}
	if authorID != uuid.Nil {
		id := authorID
		post.AuthorID = &id
	}

	if err := s.repo.Create(ctx, post); err != nil {
		return nil, err
	}
	if err := s.applyTags(ctx, post, in.TagNames); err != nil {
		return nil, err
	}
	s.invalidate(ctx)

	s.log.Info("post created",
		slog.String("id", post.ID.String()),
		slog.String("slug", post.Slug),
		slog.String("status", string(post.Status)))
	return post, nil
}

// Update replaces the editable fields of an existing post.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in WriteInput) (*domain.BlogPost, error) {
	existing, err := s.repo.ByID(ctx, id)
	if err != nil {
		return nil, err
	}

	/*
	 A FILE-SOURCED POST IS NOT EDITABLE HERE.

	 Its body lives in the repository and is indexed by the blog sync. Accepting
	 an edit would either be silently discarded on the next sync — the worst
	 outcome, because the editor watched it save — or, if it were persisted,
	 would put attacker-reachable text into a row the renderer is willing to
	 compile as MDX.
	*/
	if existing.Source == domain.SourceFile {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "body",
			Message: fmt.Sprintf(
				"this post is written in %s and is edited in the repository, not here",
				existing.FilePath),
		})
	}

	post, err := s.build(*existing, in)
	if err != nil {
		return nil, err
	}
	post.ID = id

	if err := s.repo.Update(ctx, post); err != nil {
		return nil, err
	}
	if err := s.applyTags(ctx, post, in.TagNames); err != nil {
		return nil, err
	}
	s.invalidate(ctx)

	s.log.Info("post updated",
		slog.String("id", id.String()), slog.String("slug", post.Slug))
	return post, nil
}

// build validates and normalises, starting from the existing row so counters and
// timestamps survive an edit.
func (s *Service) build(base domain.BlogPost, in WriteInput) (*domain.BlogPost, error) {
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

	body := in.Body
	if strings.TrimSpace(body) == "" {
		fields = append(fields, domain.FieldError{Field: "body", Message: "is required"})
	}

	slug := domain.Slugify(in.Slug)
	if slug == "" {
		slug = domain.Slugify(title)
	}
	if slug == "" {
		fields = append(fields, domain.FieldError{
			Field: "slug", Message: "could not be derived from the title; provide one explicitly",
		})
	}

	status := in.Status
	if status == "" {
		status = domain.PostDraft
	}
	if !status.Valid() {
		fields = append(fields, domain.FieldError{
			Field: "status", Message: "must be one of draft, scheduled, published, archived",
		})
	}

	publishedAt := in.PublishedAt
	now := s.clock.Now()

	switch status {
	case domain.PostPublished:
		// Publishing with no date stamps it now. Requiring the client to send one
		// would mean the timestamp comes from the editor's clock, which may be in
		// a different timezone or simply wrong.
		if publishedAt == nil {
			publishedAt = &now
		}
	case domain.PostScheduled:
		if publishedAt == nil {
			fields = append(fields, domain.FieldError{
				Field: "published_at", Message: "is required for a scheduled post",
			})
		} else if !publishedAt.After(now) {
			// A scheduled post whose time has passed would sit invisible until the
			// publish job's next tick, which looks exactly like a save that failed.
			fields = append(fields, domain.FieldError{
				Field: "published_at", Message: "must be in the future for a scheduled post",
			})
		}
	case domain.PostDraft, domain.PostArchived:
		// Both keep whatever date they had. An archived post that was once
		// published should still say when.
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	out := base
	out.Slug = slug
	out.Title = title
	out.Excerpt = strings.TrimSpace(in.Excerpt)
	out.Body = body

	/*
	 Format and Source are SET HERE, from constants, on every write.

	 Not copied from the input — there is none — and not left as they were. An
	 admin-authored post is Markdown from the database, full stop, and stating it
	 unconditionally means even a row that somehow acquired format="mdx" is
	 corrected the next time it is saved.
	*/
	out.Format = domain.FormatMarkdown
	out.Source = domain.SourceDatabase
	out.FilePath = ""

	out.CategoryID = in.CategoryID
	out.CoverImageID = in.CoverImageID
	out.Status = status
	out.PublishedAt = publishedAt
	out.Featured = in.Featured
	out.MetaTitle = strings.TrimSpace(in.MetaTitle)
	out.MetaDescription = strings.TrimSpace(in.MetaDescription)

	// Computed on save, never on read: it cannot change between writes, and
	// recomputing it per request would parse the whole body on every page view.
	out.ReadingMinutes = domain.ReadingMinutes(body)

	return &out, nil
}

const maxTitleLen = 200

// applyTags upserts the named tags and attaches exactly them.
//
// A nil slice means "leave the tags alone"; an empty non-nil slice means "remove
// them all". The distinction matters because a partial update that omits the
// field must not clear it, and JSON gives no other way to tell the two apart.
func (s *Service) applyTags(ctx context.Context, post *domain.BlogPost, names []string) error {
	if names == nil {
		return nil
	}

	ids, err := s.taxonomy.EnsureTags(ctx, names)
	if err != nil {
		return err
	}
	if err := s.repo.ReplaceTags(ctx, post.ID, ids); err != nil {
		return err
	}

	// Reload so the caller's response carries the tags that were actually
	// attached, rather than the names it sent — which may differ, since
	// EnsureTags normalises and de-duplicates by slug.
	refreshed, err := s.repo.ByID(ctx, post.ID)
	if err != nil {
		return err
	}
	post.Tags = refreshed.Tags
	return nil
}

// SetStatus changes only the status, for the list view's quick actions.
func (s *Service) SetStatus(ctx context.Context, id uuid.UUID, status domain.PostStatus) (*domain.BlogPost, error) {
	if !status.Valid() {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "status", Message: "must be one of draft, scheduled, published, archived",
		})
	}

	post, err := s.repo.ByID(ctx, id)
	if err != nil {
		return nil, err
	}

	// Scheduling from a quick action has no date to work with, and inventing one
	// would either publish immediately or hide the post indefinitely.
	if status == domain.PostScheduled && (post.PublishedAt == nil || !post.PublishedAt.After(s.clock.Now())) {
		return nil, domain.NewValidationError(domain.FieldError{
			Field:   "status",
			Message: "set a future publish date before scheduling this post",
		})
	}

	if status == domain.PostPublished && post.PublishedAt == nil {
		now := s.clock.Now()
		post.PublishedAt = &now
		// Status is written by the repository's dedicated SetStatus below; the
		// date needs the general updater, so both run. A post published without a
		// date sorts to the bottom of every listing and shows no date on the card.
		post.Status = status
		if err := s.repo.Update(ctx, post); err != nil {
			return nil, err
		}
		s.invalidate(ctx)
		return post, nil
	}

	if err := s.repo.SetStatus(ctx, id, status); err != nil {
		return nil, err
	}
	post.Status = status
	s.invalidate(ctx)

	s.log.Info("post status changed",
		slog.String("id", id.String()), slog.String("status", string(status)))
	return post, nil
}

// Delete moves a post to the bin.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	s.log.Info("post deleted", slog.String("id", id.String()))
	return nil
}

// Restore brings a deleted post back.
func (s *Service) Restore(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.Restore(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

// Purge removes a post permanently, freeing its slug.
//
// A file-sourced post is refused: the row would be recreated by the next blog
// sync, so purging it achieves nothing except losing its view count.
func (s *Service) Purge(ctx context.Context, id uuid.UUID) error {
	post, err := s.repo.ByID(ctx, id)
	if err != nil {
		return err
	}
	if post.Source == domain.SourceFile {
		return domain.NewValidationError(domain.FieldError{
			Field: "id",
			Message: "this post is indexed from a file; delete " + post.FilePath +
				" from the repository instead",
		})
	}

	if err := s.repo.Purge(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	s.log.Warn("post purged permanently", slog.String("id", id.String()))
	return nil
}

// invalidate bumps every family a post write can affect.
func (s *Service) invalidate(ctx context.Context) {
	cached.Invalidate(ctx, s.cache, s.log, cached.ResourceBlog, cached.ResourceStats)
}
