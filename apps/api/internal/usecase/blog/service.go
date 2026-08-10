// Package blog holds the public blog use cases.
package blog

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

// Service orchestrates public post reads.
type Service struct {
	repo     domain.BlogRepository
	taxonomy Taxonomy
	cache    domain.Cache
	clock    domain.Clock
	log      *slog.Logger
}

// TaxonomyReader is the dependency contract for reading categories and tags.
//
// Narrowed to the two read methods rather than accepting domain.TaxonomyRepository:
// the public blog service lists taxonomy, and must not be able to create or delete
// any of it.
type Taxonomy interface {
	Categories(ctx context.Context, kind domain.CategoryKind) ([]domain.Category, error)
	Tags(ctx context.Context) ([]domain.BlogTag, error)
	/*
	 EnsureTags is the one WRITE on this interface, and it is here because the
	 editor creates tags inline — typing "postgres" into the tag field and
	 pressing enter has to work without a detour through a separate taxonomy
	 screen.

	 It is also the only write. This service still cannot create, rename or
	 delete a CATEGORY: categories are a curated navigation structure with
	 descriptions and sort order, and letting a post's save path invent one would
	 fill the site's navigation with typos.
	*/
	EnsureTags(ctx context.Context, names []string) ([]uuid.UUID, error)
}

// New constructs the service.
func New(repo domain.BlogRepository, taxonomy Taxonomy, cache domain.Cache, clock domain.Clock, log *slog.Logger) *Service {
	return &Service{
		repo:     repo,
		taxonomy: taxonomy,
		cache:    cache,
		clock:    clock,
		log:      log,
	}
}

// maxTagFilters caps how many tags one query may combine, for the same reason the
// project handler caps tech filters: an unbounded repeated parameter builds an
// unbounded IN list and a cache key to match.
const maxTagFilters = 6

// ListQuery is a validated public list request.
type ListQuery struct {
	Page     int
	PerPage  int
	Sort     string
	Category string
	Tags     []string
	Featured *bool
}

// List returns a page of publicly visible posts.
//
// Status and the publication bound are set HERE, never taken from the caller. A
// public endpoint that accepted `?status=draft` would serve unpublished writing, and
// one that omitted PublishedBefore would serve scheduled posts the moment they were
// saved — which would make the scheduled state decorative.
func (s *Service) List(ctx context.Context, q ListQuery) (domain.Page[domain.BlogPost], error) {
	var zero domain.Page[domain.BlogPost]

	page := domain.NewPageRequest(q.Page, q.PerPage)

	if q.Sort != "" {
		fields, unknown := domain.ParseSort(q.Sort, domain.BlogSortColumns)
		if len(unknown) > 0 {
			return zero, domain.NewValidationError(domain.FieldError{
				Field: "sort",
				Message: fmt.Sprintf("unknown sort field(s): %s — allowed: %s",
					strings.Join(unknown, ", "), allowedSortFields()),
			})
		}
		page.Sort = fields
	}

	if len(q.Tags) > maxTagFilters {
		return zero, domain.NewValidationError(domain.FieldError{
			Field:   "tag",
			Message: fmt.Sprintf("at most %d tags may be combined", maxTagFilters),
		})
	}

	now := s.clock.Now()
	filter := domain.BlogFilter{
		Status:          domain.PostPublished,
		PublishedBefore: &now,
		CategorySlug:    q.Category,
		TagSlugs:        q.Tags,
		Featured:        q.Featured,
	}

	// The cache key deliberately does NOT include `now`. Including it would make
	// every request a unique key and the cache a pure memory leak. The five-minute
	// content TTL is the bound on how long a just-published post stays invisible,
	// and publishing bumps the epoch anyway.
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceBlog, listCacheKey(filter, page), cached.TTLContent,
		func(ctx context.Context) (domain.Page[domain.BlogPost], error) {
			return s.repo.List(ctx, filter, page)
		},
	)
}

// BySlug returns one publicly visible post.
//
// Draft, archived and not-yet-due scheduled posts are all 404 rather than 403:
// telling an anonymous visitor that a slug exists but is unpublished leaks the
// content pipeline, and for a scheduled post it leaks the publication date too.
func (s *Service) BySlug(ctx context.Context, slug string) (*domain.BlogPost, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "slug", Message: "is required",
		})
	}

	post, err := cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceBlog, "slug:"+strings.ToLower(slug), cached.TTLContent,
		func(ctx context.Context) (*domain.BlogPost, error) {
			return s.repo.BySlug(ctx, slug)
		},
	)
	if err != nil {
		return nil, err
	}

	// IsPublic is evaluated against the clock AFTER the cache read, not before it.
	// A post scheduled for 14:00 and cached at 13:58 would otherwise stay hidden
	// until the entry expired, because the cached answer would be the miss rather
	// than the row.
	if post == nil || !post.IsPublic(s.clock.Now()) {
		return nil, domain.ErrNotFound
	}
	return post, nil
}

// Featured returns the posts the blog index highlights.
func (s *Service) Featured(ctx context.Context, limit int) ([]domain.BlogPost, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceBlog, "featured:"+strconv.Itoa(limit), cached.TTLContent,
		func(ctx context.Context) ([]domain.BlogPost, error) {
			return s.repo.Featured(ctx, limit)
		},
	)
}

// Latest returns the most recent posts, for the landing page and the feed.
func (s *Service) Latest(ctx context.Context, limit int) ([]domain.BlogPost, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceBlog, "latest:"+strconv.Itoa(limit), cached.TTLContent,
		func(ctx context.Context) ([]domain.BlogPost, error) {
			return s.repo.Latest(ctx, limit)
		},
	)
}

// Slugs returns every publicly visible slug, for generateStaticParams and the
// sitemap.
func (s *Service) Slugs(ctx context.Context) ([]string, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceBlog, "slugs", cached.TTLContent,
		s.repo.Slugs,
	)
}

// Related returns posts sharing tags with the given one.
func (s *Service) Related(ctx context.Context, postID uuid.UUID, limit int) ([]domain.BlogPost, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceBlog, "related:"+postID.String()+":"+strconv.Itoa(limit), cached.TTLContent,
		func(ctx context.Context) ([]domain.BlogPost, error) {
			return s.repo.Related(ctx, postID, limit)
		},
	)
}

// Filters is the filter-bar payload: the categories and tags in use.
type Filters struct {
	Categories []domain.Category
	Tags       []domain.BlogTag
}

// Filters returns the taxonomy the filter UI offers.
//
// Empty categories and unused tags are both dropped. A filter chip that matches
// nothing is a dead end the visitor only discovers by clicking it and landing on an
// empty list — and it is worse than a missing chip, because it implies content
// exists.
//
// The counts come from denormalised columns maintained by triggers
// (categories.item_count, blog_tags.post_count), so this filter costs nothing
// beyond the rows it already loaded.
func (s *Service) Filters(ctx context.Context) (*Filters, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceBlog, "filters", cached.TTLContent,
		func(ctx context.Context) (*Filters, error) {
			categories, err := s.taxonomy.Categories(ctx, domain.CategoryBlog)
			if err != nil {
				return nil, err
			}
			tags, err := s.taxonomy.Tags(ctx)
			if err != nil {
				return nil, err
			}

			usedCategories := make([]domain.Category, 0, len(categories))
			for _, c := range categories {
				if c.ItemCount > 0 {
					usedCategories = append(usedCategories, c)
				}
			}
			usedTags := make([]domain.BlogTag, 0, len(tags))
			for _, t := range tags {
				if t.PostCount > 0 {
					usedTags = append(usedTags, t)
				}
			}
			return &Filters{Categories: usedCategories, Tags: usedTags}, nil
		},
	)
}

// RecordView increments a post's view counter.
//
// Fire-and-forget: a page must not fail to render because a counter could not be
// written, and nobody visits for the counter.
func (s *Service) RecordView(ctx context.Context, id uuid.UUID) {
	if err := s.repo.IncrementViews(ctx, id); err != nil {
		s.log.Warn("failed to record post view",
			slog.String("post_id", id.String()),
			slog.String("error", err.Error()))
	}
}

// PublishDue promotes scheduled posts whose time has arrived.
//
// Called from the scheduler rather than from a request. Returns how many were
// published so the caller can log a number instead of "done".
func (s *Service) PublishDue(ctx context.Context) (int, error) {
	now := s.clock.Now()

	due, err := s.repo.DuePublish(ctx, now, domain.MaxPerPage)
	if err != nil {
		return 0, err
	}
	if len(due) == 0 {
		return 0, nil
	}

	ids := make([]uuid.UUID, 0, len(due))
	for _, p := range due {
		ids = append(ids, p.ID)
	}
	if err := s.repo.MarkPublished(ctx, ids); err != nil {
		return 0, err
	}

	// Invalidated after the write, not before: bumping the epoch first would leave
	// a window in which a reader repopulates the cache from the pre-publish state
	// and pins it for the whole TTL.
	cached.Invalidate(ctx, s.cache, s.log, cached.ResourceBlog)

	s.log.Info("published scheduled posts", slog.Int("count", len(ids)))
	return len(ids), nil
}

// ---------------------------------------------------------------------------
// internals
// ---------------------------------------------------------------------------

// listCacheKey builds a stable key from every input that changes the result.
func listCacheKey(f domain.BlogFilter, p domain.PageRequest) string {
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
	if len(f.TagSlugs) > 0 {
		b.WriteString(":t")
		b.WriteString(strings.Join(f.TagSlugs, ","))
	}
	if f.Featured != nil {
		b.WriteString(":f")
		b.WriteString(strconv.FormatBool(*f.Featured))
	}
	return b.String()
}

// allowedSortFields renders the allowlist for an error message, sorted so the text
// is stable — Go map iteration order is randomised, and an error message that
// reshuffles itself cannot be tested against.
func allowedSortFields() string {
	fields := make([]string, 0, len(domain.BlogSortColumns))
	for name := range domain.BlogSortColumns {
		fields = append(fields, name)
	}
	slices.Sort(fields)
	return strings.Join(fields, ", ")
}
