package postgres

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// TaxonomyRepo implements the category half of domain.TaxonomyRepository.
//
// The blog-tag methods are declared on the same port and land with Phase 3, where
// posts exist to tag. Until then this type deliberately does not claim to satisfy
// the full interface — an unimplemented method that returns nil would be a lie the
// compiler cannot catch.
type TaxonomyRepo struct {
	db *gorm.DB
}

// NewTaxonomyRepo constructs the repository.
func NewTaxonomyRepo(db *gorm.DB) *TaxonomyRepo { return &TaxonomyRepo{db: db} }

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
