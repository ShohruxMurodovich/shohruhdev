package handler

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/blog"
)

// maxTagFilters caps how many tags one query may combine. Mirrors the use case's
// own limit; enforced here too so an oversized query is rejected before it becomes
// a cache key.
const maxTagFilters = 6

// Blog serves the public blog endpoints.
type Blog struct {
	svc          *blog.Service
	mediaBaseURL string
}

// NewBlog constructs the handler.
func NewBlog(svc *blog.Service, mediaBaseURL string) *Blog {
	return &Blog{svc: svc, mediaBaseURL: mediaBaseURL}
}

// List returns a page of published posts.
func (h *Blog) List(c fiber.Ctx) error {
	q := blog.ListQuery{
		Page:     queryInt(c, "page", 0),
		PerPage:  queryInt(c, "per_page", 0),
		Sort:     c.Query("sort"),
		Category: strings.TrimSpace(c.Query("category")),
		Tags:     tagFilters(c),
	}

	if raw := c.Query("featured"); raw != "" {
		featured, err := strconv.ParseBool(raw)
		if err != nil {
			return response.Fail(c, domain.NewValidationError(domain.FieldError{
				Field: "featured", Message: "must be true or false",
			}))
		}
		q.Featured = &featured
	}

	page, err := h.svc.List(c.Context(), q)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Paginated(c, mapPage(page, h.mediaBaseURL))
}

// BySlug returns one article.
func (h *Blog) BySlug(c fiber.Ctx) error {
	post, err := h.svc.BySlug(c.Context(), c.Params("slug"))
	if err != nil {
		return response.Fail(c, err)
	}

	// Recorded on the request goroutine, before the response is written.
	// Deliberately NOT in a `go func()`: Fiber's Ctx is pooled and reclaimed when
	// the handler returns, so a goroutine outliving the handler and touching
	// c.Context() is a use-after-free.
	h.svc.RecordView(c.Context(), post.ID)

	return response.OK(c, dto.PostDetailFrom(*post, h.mediaBaseURL))
}

// Related returns posts sharing tags with the given one.
func (h *Blog) Related(c fiber.Ctx) error {
	post, err := h.svc.BySlug(c.Context(), c.Params("slug"))
	if err != nil {
		return response.Fail(c, err)
	}

	related, err := h.svc.Related(c.Context(), post.ID, queryInt(c, "limit", 3))
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, mapCards(related, h.mediaBaseURL))
}

// Featured returns the highlighted posts.
func (h *Blog) Featured(c fiber.Ctx) error {
	posts, err := h.svc.Featured(c.Context(), queryInt(c, "limit", 3))
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, mapCards(posts, h.mediaBaseURL))
}

// Latest returns the most recent posts, for the landing page and the feed.
func (h *Blog) Latest(c fiber.Ctx) error {
	posts, err := h.svc.Latest(c.Context(), queryInt(c, "limit", 5))
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, mapCards(posts, h.mediaBaseURL))
}

// Slugs returns every publicly visible slug, for generateStaticParams, the sitemap
// and the RSS feed.
func (h *Blog) Slugs(c fiber.Ctx) error {
	slugs, err := h.svc.Slugs(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, slugs)
}

// Filters returns the categories and tags in use.
func (h *Blog) Filters(c fiber.Ctx) error {
	filters, err := h.svc.Filters(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.BlogFiltersFrom(filters))
}

// ---------------------------------------------------------------------------
// internals
// ---------------------------------------------------------------------------

func mapCards(posts []domain.BlogPost, mediaBaseURL string) []dto.PostCard {
	cards := make([]dto.PostCard, 0, len(posts))
	for _, p := range posts {
		cards = append(cards, dto.PostCardFrom(p, mediaBaseURL))
	}
	return cards
}

func mapPage(page domain.Page[domain.BlogPost], mediaBaseURL string) domain.Page[dto.PostCard] {
	return domain.Page[dto.PostCard]{
		Items:      mapCards(page.Items, mediaBaseURL),
		Page:       page.Page,
		PerPage:    page.PerPage,
		Total:      page.Total,
		TotalPages: page.TotalPages,
		HasNext:    page.HasNext,
		HasPrev:    page.HasPrev,
	}
}

// tagFilters reads and normalises repeated `?tag=` parameters.
//
// Sorted so `?tag=go&tag=sql` and `?tag=sql&tag=go` produce one cache entry rather
// than two for an identical result, and deduplicated because the repository's
// "has all of these tags" count would otherwise be unsatisfiable.
func tagFilters(c fiber.Ctx) []string {
	raw := c.Request().URI().QueryArgs().PeekMulti("tag")
	if len(raw) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, b := range raw {
		// Comma-separated values are accepted too, since `?tag=go,sql` is the form
		// a URL-building client naturally produces.
		for _, part := range strings.Split(string(b), ",") {
			part = strings.ToLower(strings.TrimSpace(part))
			if part == "" {
				continue
			}
			if _, dup := seen[part]; dup {
				continue
			}
			seen[part] = struct{}{}
			out = append(out, part)
			if len(out) == maxTagFilters {
				sortStrings(out)
				return out
			}
		}
	}
	sortStrings(out)
	return out
}
