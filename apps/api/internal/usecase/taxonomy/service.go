// Package taxonomy holds the admin use cases for categories and tags.
//
// Separate from project and blog because the taxonomy is SHARED: one category
// table serves both, scoped by kind. Putting the writes in either service would
// mean the other imported it, or that "create a category" existed twice with two
// slightly different validations.
package taxonomy

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/cached"
)

// Service is the taxonomy use case.
type Service struct {
	repo  domain.TaxonomyRepository
	cache domain.Cache
	log   *slog.Logger
}

// New constructs the service.
func New(repo domain.TaxonomyRepository, cache domain.Cache, log *slog.Logger) *Service {
	return &Service{repo: repo, cache: cache, log: log}
}

// ---------------------------------------------------------------------------
// categories
// ---------------------------------------------------------------------------

// Categories lists every category of a kind. An empty kind lists both.
func (s *Service) Categories(ctx context.Context, kind domain.CategoryKind) ([]domain.Category, error) {
	if kind != "" && !kind.Valid() {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "kind", Message: "must be project or blog",
		})
	}
	return s.repo.Categories(ctx, kind)
}

// CategoryByID loads one category.
func (s *Service) CategoryByID(ctx context.Context, id uuid.UUID) (*domain.Category, error) {
	return s.repo.CategoryByID(ctx, id)
}

// CategoryInput is a create or update.
type CategoryInput struct {
	Slug        string
	Name        string
	Description string
	Kind        domain.CategoryKind
	Icon        string
	SortOrder   int
}

// CreateCategory adds a category.
func (s *Service) CreateCategory(ctx context.Context, in CategoryInput) (*domain.Category, error) {
	category, err := buildCategory(domain.Category{}, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateCategory(ctx, category); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	s.log.Info("category created",
		slog.String("id", category.ID.String()),
		slog.String("slug", category.Slug),
		slog.String("kind", string(category.Kind)))
	return category, nil
}

// UpdateCategory replaces a category's fields.
//
// The KIND is not editable. Moving a category from `project` to `blog` would
// orphan every item that referenced it — the rows keep their category_id, and the
// listing that filters by kind stops finding them, so content disappears from the
// site with nothing to indicate why. Delete and recreate is the honest path, and
// it forces the reassignment to be explicit.
func (s *Service) UpdateCategory(ctx context.Context, id uuid.UUID, in CategoryInput) (*domain.Category, error) {
	existing, err := s.repo.CategoryByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.Kind != "" && in.Kind != existing.Kind {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "kind",
			Message: "cannot be changed; everything filed under this category " +
				"would stop appearing in its listings",
		})
	}
	in.Kind = existing.Kind

	category, err := buildCategory(*existing, in)
	if err != nil {
		return nil, err
	}
	category.ID = id

	if err := s.repo.UpdateCategory(ctx, category); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return category, nil
}

// DeleteCategory removes a category.
//
// The schema sets referencing rows' category_id to NULL rather than cascading, so
// a project keeps existing without a category. That is the right trade — losing a
// case study because somebody tidied the taxonomy would be far worse — but it does
// mean the content becomes unfiled, so the count goes in the log.
func (s *Service) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	existing, err := s.repo.CategoryByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteCategory(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)

	level := s.log.Info
	if existing.ItemCount > 0 {
		level = s.log.Warn
	}
	level("category deleted",
		slog.String("id", id.String()),
		slog.String("slug", existing.Slug),
		slog.Int("unfiled_items", existing.ItemCount))
	return nil
}

func buildCategory(base domain.Category, in CategoryInput) (*domain.Category, error) {
	var fields []domain.FieldError

	name := strings.TrimSpace(in.Name)
	if name == "" {
		fields = append(fields, domain.FieldError{Field: "name", Message: "is required"})
	}
	if !in.Kind.Valid() {
		fields = append(fields, domain.FieldError{
			Field: "kind", Message: "must be project or blog",
		})
	}

	slug := domain.Slugify(in.Slug)
	if slug == "" {
		slug = domain.Slugify(name)
	}
	if slug == "" {
		fields = append(fields, domain.FieldError{
			Field: "slug", Message: "could not be derived from the name",
		})
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	out := base
	out.Slug = slug
	out.Name = name
	out.Description = strings.TrimSpace(in.Description)
	out.Kind = in.Kind
	out.Icon = strings.TrimSpace(in.Icon)
	out.SortOrder = in.SortOrder
	return &out, nil
}

// ---------------------------------------------------------------------------
// tags
// ---------------------------------------------------------------------------

// Tags lists every tag.
func (s *Service) Tags(ctx context.Context) ([]domain.BlogTag, error) {
	return s.repo.Tags(ctx)
}

// TagInput is a create or update.
//
// No description field: a tag is a one-word label on a chip, and the schema has
// nowhere to put prose. Categories are the ones with descriptions, because they
// head a listing page that has room for one.
type TagInput struct {
	Slug  string
	Name  string
	Color string
}

// CreateTag adds a tag.
func (s *Service) CreateTag(ctx context.Context, in TagInput) (*domain.BlogTag, error) {
	tag, err := buildTag(domain.BlogTag{}, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateTag(ctx, tag); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return tag, nil
}

// UpdateTag replaces a tag's fields.
func (s *Service) UpdateTag(ctx context.Context, id uuid.UUID, in TagInput) (*domain.BlogTag, error) {
	tag, err := buildTag(domain.BlogTag{ID: id}, in)
	if err != nil {
		return nil, err
	}
	tag.ID = id
	if err := s.repo.UpdateTag(ctx, tag); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return tag, nil
}

// DeleteTag removes a tag and its post attachments.
func (s *Service) DeleteTag(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.DeleteTag(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	s.log.Info("tag deleted", slog.String("id", id.String()))
	return nil
}

func buildTag(base domain.BlogTag, in TagInput) (*domain.BlogTag, error) {
	var fields []domain.FieldError

	name := strings.TrimSpace(in.Name)
	if name == "" {
		fields = append(fields, domain.FieldError{Field: "name", Message: "is required"})
	}
	slug := domain.Slugify(in.Slug)
	if slug == "" {
		slug = domain.Slugify(name)
	}
	if slug == "" {
		fields = append(fields, domain.FieldError{
			Field: "slug", Message: "could not be derived from the name",
		})
	}
	color := strings.TrimSpace(in.Color)
	if color != "" && !isHexColor(color) {
		fields = append(fields, domain.FieldError{
			Field: "color", Message: "must be a hex colour like #4EA4DD",
		})
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	out := base
	out.Slug = slug
	out.Name = name
	out.Color = color
	return &out, nil
}

/*
isHexColor checks the shape of a colour before it reaches a style attribute.

The value is rendered into inline CSS on a tag chip. Anything that is not a hex
triple can carry a second declaration or a url() — `#fff; background: url(...)`
— so the format is checked rather than escaped: there is exactly one shape this
field may take, and stating it is simpler and safer than sanitising everything
it must not be.
*/
func isHexColor(s string) bool {
	if len(s) != 4 && len(s) != 7 {
		return false
	}
	if s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		isDigit := c >= '0' && c <= '9'
		isHex := (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isDigit && !isHex {
			return false
		}
	}
	return true
}

// invalidate bumps every family a taxonomy write touches.
//
// Both content families, because a category name appears on project cards and
// post cards alike, and a rename that showed up in one place but not the other
// would look like a caching bug to whoever reported it.
func (s *Service) invalidate(ctx context.Context) {
	cached.Invalidate(ctx, s.cache, s.log,
		cached.ResourceProjects, cached.ResourceBlog, cached.ResourceStats)
}
