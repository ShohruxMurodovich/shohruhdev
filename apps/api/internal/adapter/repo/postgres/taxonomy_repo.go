package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// TaxonomyRepo implements domain.TaxonomyRepository — categories and blog tags.
type TaxonomyRepo struct {
	db *gorm.DB
}

// NewTaxonomyRepo constructs the repository.
func NewTaxonomyRepo(db *gorm.DB) *TaxonomyRepo { return &TaxonomyRepo{db: db} }

// Compile-time proof that the port is satisfied. This assertion could only be
// added once the tag half existed — until Phase 3 the type deliberately did not
// claim to implement the full interface, because a method returning nil to satisfy
// a compiler is a lie the compiler cannot catch.
var _ domain.TaxonomyRepository = (*TaxonomyRepo)(nil)

// CreateCategory inserts a category.
func (r *TaxonomyRepo) CreateCategory(ctx context.Context, c *domain.Category) error {
	if c.ID == uuid.Nil {
		c.ID = domain.NewID()
	}
	row := model.CategoryFromDomain(*c)
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return translate(err)
	}
	c.CreatedAt, c.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpdateCategory replaces a category's mutable columns.
//
// item_count is excluded: it is a denormalised count maintained by the database,
// and letting a form overwrite it would let a stale client reset it to zero.
func (r *TaxonomyRepo) UpdateCategory(ctx context.Context, c *domain.Category) error {
	row := model.CategoryFromDomain(*c)
	res := r.db.WithContext(ctx).
		Model(&model.Category{}).
		Where("id = ?", c.ID).
		Select("slug", "name", "description", "kind", "icon", "sort_order").
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// DeleteCategory removes a category.
//
// Projects referencing it are not deleted — the foreign key is ON DELETE SET NULL,
// so they become uncategorised. Cascading would delete portfolio content as a side
// effect of tidying a taxonomy, which is never what anybody means.
func (r *TaxonomyRepo) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Category{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// CategoryByID loads one category.
func (r *TaxonomyRepo) CategoryByID(ctx context.Context, id uuid.UUID) (*domain.Category, error) {
	var row model.Category
	if err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// CategoryBySlug loads one category within a kind.
//
// Scoped by kind because uniqueness is per kind: "Backend" can exist as both a
// project category and a blog category, and a slug lookup that ignored kind would
// return whichever row Postgres happened to reach first.
func (r *TaxonomyRepo) CategoryBySlug(ctx context.Context, kind domain.CategoryKind, slug string) (*domain.Category, error) {
	var row model.Category
	if err := r.db.WithContext(ctx).
		First(&row, "kind = ? AND slug = ?", kind, slug).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// Categories returns every category of a kind, or all of them when kind is empty.
func (r *TaxonomyRepo) Categories(ctx context.Context, kind domain.CategoryKind) ([]domain.Category, error) {
	q := r.db.WithContext(ctx)
	if kind != "" {
		q = q.Where("kind = ?", kind)
	}

	var rows []model.Category
	if err := q.Order("sort_order ASC, name ASC").Find(&rows).Error; err != nil {
		return nil, translate(err)
	}
	out := make([]domain.Category, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// blog tags
// ---------------------------------------------------------------------------

// CreateTag inserts a tag.
func (r *TaxonomyRepo) CreateTag(ctx context.Context, t *domain.BlogTag) error {
	if t.ID == uuid.Nil {
		t.ID = domain.NewID()
	}
	row := model.BlogTagFromDomain(*t)
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return translate(err)
	}
	t.CreatedAt, t.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpdateTag replaces a tag's mutable columns.
//
// post_count is excluded: it is maintained by trg_blog_post_tags_count, and letting
// an edit form write it would let a stale client reset it to zero.
func (r *TaxonomyRepo) UpdateTag(ctx context.Context, t *domain.BlogTag) error {
	row := model.BlogTagFromDomain(*t)
	res := r.db.WithContext(ctx).
		Model(&model.BlogTag{}).
		Where("id = ?", t.ID).
		Select("slug", "name", "color").
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// DeleteTag removes a tag.
//
// blog_post_tags is ON DELETE CASCADE, so the posts keep existing and simply lose
// the label. That is the right asymmetry: deleting a tag is a taxonomy decision and
// must never delete writing.
func (r *TaxonomyRepo) DeleteTag(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.BlogTag{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// TagBySlug loads one tag.
func (r *TaxonomyRepo) TagBySlug(ctx context.Context, slug string) (*domain.BlogTag, error) {
	var row model.BlogTag
	if err := r.db.WithContext(ctx).First(&row, "slug = ?", slug).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// Tags returns every tag, most-used first.
//
// The tag cloud is the main consumer, and a cloud sorted alphabetically hides the
// subjects the blog is actually about behind whichever ones start with "a".
func (r *TaxonomyRepo) Tags(ctx context.Context) ([]domain.BlogTag, error) {
	var rows []model.BlogTag
	if err := r.db.WithContext(ctx).
		Order("post_count DESC, name ASC").
		Find(&rows).Error; err != nil {
		return nil, translate(err)
	}
	out := make([]domain.BlogTag, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// EnsureTags upserts tags by slug and returns their IDs in the order given.
//
// Exists so the editor can type a new tag inline without a separate create step.
// The name is only written on insert — ON CONFLICT DO UPDATE would let typing
// "postgres" rename an existing "PostgreSQL" tag across every post that carries it.
// DO NOTHING plus a re-read keeps the established display name authoritative.
func (r *TaxonomyRepo) EnsureTags(ctx context.Context, names []string) ([]uuid.UUID, error) {
	if len(names) == 0 {
		return []uuid.UUID{}, nil
	}

	ids := make([]uuid.UUID, 0, len(names))
	seen := make(map[string]struct{}, len(names))

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, name := range names {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			slug := domain.Slugify(name)
			if slug == "" {
				// No ASCII slug survives. Reported rather than skipped: silently
				// dropping a tag the author typed leaves them looking at a post
				// that is missing a label they believe they added.
				return domain.NewValidationError(domain.FieldError{
					Field:   "tags",
					Message: fmt.Sprintf("%q cannot be turned into a URL slug; please give it a Latin-script name", name),
				})
			}
			if _, dup := seen[slug]; dup {
				continue
			}
			seen[slug] = struct{}{}

			row := model.BlogTag{
				ID:   domain.NewID(),
				Slug: slug,
				Name: name,
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "slug"}},
				DoNothing: true,
			}).Create(&row).Error; err != nil {
				return translate(err)
			}

			// Always re-read. On a conflict DO NOTHING leaves row.ID as the
			// generated value while the surviving row keeps its original — using
			// the generated one would attach the post to a tag that is not there.
			var existing model.BlogTag
			if err := tx.Select("id").First(&existing, "slug = ?", slug).Error; err != nil {
				return translate(err)
			}
			ids = append(ids, existing.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// UpsertCategory inserts or updates by (kind, slug).
//
// Not on the port — the seed command uses it directly. Keyed on the natural key so
// re-running the seed updates the existing row instead of failing on the unique
// constraint, which is what makes `make seed` safe to run twice.
func (r *TaxonomyRepo) UpsertCategory(ctx context.Context, c *domain.Category) error {
	if c.ID == uuid.Nil {
		c.ID = domain.NewID()
	}
	row := model.CategoryFromDomain(*c)

	err := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "kind"}, {Name: "slug"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"name", "description", "icon", "sort_order",
			}),
		}).
		Create(&row).Error
	if err != nil {
		return translate(err)
	}
	return nil
}
