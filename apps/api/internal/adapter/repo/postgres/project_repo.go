package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// ProjectRepo implements domain.ProjectRepository.
type ProjectRepo struct {
	db *gorm.DB
}

// NewProjectRepo constructs the repository.
func NewProjectRepo(db *gorm.DB) *ProjectRepo { return &ProjectRepo{db: db} }

// Compile-time proof that the port is satisfied. Without this the mismatch
// surfaces at container construction, several files away from the cause.
var _ domain.ProjectRepository = (*ProjectRepo)(nil)

// projectsTable is the table name, used by the raw-SQL paths.
const projectsTable = "projects"

// Create inserts a project.
func (r *ProjectRepo) Create(ctx context.Context, p *domain.Project) error {
	if p.ID == uuid.Nil {
		p.ID = domain.NewID()
	}
	row := model.ProjectFromDomain(*p)

	if err := r.db.WithContext(ctx).
		// Associations are nil coming out of the mapper, but Omit makes that a
		// property of the query rather than of the mapper — a future field added
		// to the mapper cannot accidentally cascade a write into categories.
		Omit(clause.Associations).
		Create(&row).Error; err != nil {
		return translate(err)
	}

	// Read the database-assigned timestamps back onto the caller's entity, so a
	// handler can return the created row without a second query.
	p.CreatedAt = row.CreatedAt
	p.UpdatedAt = row.UpdatedAt
	return nil
}

// UpsertBySlug inserts a project, or updates the live row with that slug.
//
// Not on the port — the seed command uses it directly, which is what makes
// `make seed` safe to run twice. Application code goes through Create/Update so
// that "does this already exist?" stays an explicit decision.
//
// TargetWhere is required, not optional. The uniqueness constraint is a PARTIAL
// index (`WHERE deleted_at IS NULL`), and Postgres will not infer a partial index
// from `ON CONFLICT (slug)` alone — it answers "there is no unique or exclusion
// constraint matching the ON CONFLICT specification" instead. The predicate has to
// match the index definition exactly.
func (r *ProjectRepo) UpsertBySlug(ctx context.Context, p *domain.Project) error {
	if p.ID == uuid.Nil {
		p.ID = domain.NewID()
	}
	row := model.ProjectFromDomain(*p)

	err := r.db.WithContext(ctx).
		Omit(clause.Associations).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "slug"}},
			TargetWhere: clause.Where{
				Exprs: []clause.Expression{clause.Expr{SQL: "deleted_at IS NULL"}},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"title", "summary",
				"problem", "solution", "challenges", "architecture",
				"role", "company", "tech_stack", "metrics",
				"category_id", "repo_url", "live_url", "case_study_url",
				"cover_image_id", "status", "featured", "sort_order",
				"started_at", "ended_at", "meta_title", "meta_description",
			}),
		}).
		Create(&row).Error
	if err != nil {
		return translate(err)
	}
	return nil
}

// Update replaces every mutable column on an existing project.
//
// Select(everything-except-immutables) rather than Save: GORM's Save skips zero
// values on a struct update in some configurations, which would make clearing a
// field impossible — a user who deletes the text in `live_url` expects it gone,
// not silently retained.
func (r *ProjectRepo) Update(ctx context.Context, p *domain.Project) error {
	row := model.ProjectFromDomain(*p)

	res := r.db.WithContext(ctx).
		Model(&model.Project{}).
		Where("id = ?", p.ID).
		Omit(clause.Associations).
		Select(
			"slug", "title", "summary",
			"problem", "solution", "challenges", "architecture",
			"role", "company", "tech_stack", "metrics",
			"category_id", "repo_url", "live_url", "case_study_url",
			"cover_image_id", "status", "featured", "sort_order",
			"started_at", "ended_at", "meta_title", "meta_description",
		).
		Updates(&row)

	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// SoftDelete sets deleted_at. The row stays, so the slug stays reserved under the
// partial unique index until Purge frees it.
func (r *ProjectRepo) SoftDelete(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Project{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// Restore clears deleted_at.
//
// Unscoped is mandatory: the row is soft-deleted, so GORM's automatic
// `deleted_at IS NULL` filter would exclude the very row being restored and the
// update would match nothing.
func (r *ProjectRepo) Restore(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Unscoped().
		Model(&model.Project{}).
		Where("id = ?", id).
		Update("deleted_at", nil)

	if res.Error != nil {
		// A restore can legitimately fail with a conflict: another project may
		// have taken the slug while this one was deleted, and the partial unique
		// index only covers live rows. translate turns that into ErrConflict,
		// which the handler reports as 409 rather than a 500.
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// Purge deletes the row permanently, freeing the slug.
func (r *ProjectRepo) Purge(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Unscoped().Delete(&model.Project{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ByID loads one project with its associations.
func (r *ProjectRepo) ByID(ctx context.Context, id uuid.UUID) (*domain.Project, error) {
	var row model.Project
	if err := r.withAssociations(r.db.WithContext(ctx)).
		First(&row, "id = ?", id).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// BySlug loads one project by slug.
//
// The slug column is citext, so the comparison is case-insensitive in the
// database — /projects/Proctoring-UZ and /projects/proctoring-uz resolve to the
// same row without the query having to lower() either side, which would also
// discard the index.
func (r *ProjectRepo) BySlug(ctx context.Context, slug string) (*domain.Project, error) {
	var row model.Project
	if err := r.withAssociations(r.db.WithContext(ctx)).
		First(&row, "slug = ?", slug).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// List returns a filtered, sorted page of projects.
func (r *ProjectRepo) List(ctx context.Context, f domain.ProjectFilter, p domain.PageRequest) (domain.Page[domain.Project], error) {
	var zero domain.Page[domain.Project]

	total, err := r.Count(ctx, f)
	if err != nil {
		return zero, err
	}
	// Skip the second query when the filter matched nothing. Not just an
	// optimisation: it also means an out-of-range page number returns an empty
	// page rather than a pointless scan.
	if total == 0 {
		return domain.NewPage([]domain.Project{}, p, 0), nil
	}

	q := r.filtered(r.db.WithContext(ctx), f)
	// Category and cover image are joined for the card; Images is not. A list of
	// twenty projects would otherwise fan out into a second query returning every
	// screenshot of every project, none of which the card renders.
	q = q.Preload("Category").Preload("CoverImage")

	// sort_order first, then newest work: the manual order is an editorial
	// decision and has to win over recency.
	q = applySort(q, p.Sort, "sort_order ASC, started_at DESC NULLS LAST, created_at DESC")
	q = applyPage(q, p)

	var rows []model.Project
	if err := q.Find(&rows).Error; err != nil {
		return zero, translate(err)
	}

	items := make([]domain.Project, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.ToDomain())
	}
	return domain.NewPage(items, p, total), nil
}

// Featured returns published, featured projects for the landing page.
func (r *ProjectRepo) Featured(ctx context.Context, limit int) ([]domain.Project, error) {
	if limit <= 0 || limit > domain.MaxPerPage {
		limit = 6
	}

	var rows []model.Project
	err := r.db.WithContext(ctx).
		Preload("Category").
		Preload("CoverImage").
		Where("status = ? AND featured", domain.ProjectPublished).
		Order("sort_order ASC, started_at DESC NULLS LAST").
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}

	out := make([]domain.Project, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// Slugs returns every published slug, for generateStaticParams and the sitemap.
func (r *ProjectRepo) Slugs(ctx context.Context) ([]string, error) {
	var slugs []string
	err := r.db.WithContext(ctx).
		Model(&model.Project{}).
		Where("status = ?", domain.ProjectPublished).
		Order("sort_order ASC").
		Pluck("slug", &slugs).Error
	if err != nil {
		return nil, translate(err)
	}
	if slugs == nil {
		slugs = []string{}
	}
	return slugs, nil
}

// IncrementViews bumps the view counter.
//
// UpdateColumn, not Update: it skips GORM's hooks and its automatic updated_at
// handling. The database-side trigger has a matching guard — a counter-only write
// carries the old updated_at forward — so a page view does not advertise a content
// change to the sitemap. See migration 20260801090600.
//
// gorm.Expr rather than read-modify-write, so two concurrent views cannot both
// read 41 and both write 42.
func (r *ProjectRepo) IncrementViews(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Model(&model.Project{}).
		Where("id = ?", id).
		UpdateColumn("view_count", gorm.Expr("view_count + 1"))

	if res.Error != nil {
		return translate(res.Error)
	}
	// Deliberately does NOT return ErrNotFound for zero rows. A view recorded
	// against a project deleted a moment ago is not an error worth surfacing —
	// the caller treats this as fire-and-forget.
	return nil
}

// ReplaceImages swaps a project's gallery for the supplied set, atomically.
func (r *ProjectRepo) ReplaceImages(ctx context.Context, projectID uuid.UUID, images []domain.ProjectImage) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Delete-then-insert rather than a diff. The set is small (a handful of
		// screenshots), the order is positional, and a diff would have to handle
		// reordering as well as membership — more code for no benefit.
		if err := tx.Where("project_id = ?", projectID).
			Delete(&model.ProjectImage{}).Error; err != nil {
			return translate(err)
		}
		if len(images) == 0 {
			return nil
		}

		rows := make([]model.ProjectImage, 0, len(images))
		for i, img := range images {
			if img.ID == uuid.Nil {
				img.ID = domain.NewID()
			}
			img.ProjectID = projectID
			img.SortOrder = i
			rows = append(rows, model.ProjectImageFromDomain(img))
		}
		if err := tx.Omit(clause.Associations).Create(&rows).Error; err != nil {
			return translate(err)
		}
		return nil
	})
}

// Reorder rewrites sort_order to match the given sequence.
func (r *ProjectRepo) Reorder(ctx context.Context, orderedIDs []uuid.UUID) error {
	return reorder(r.db.WithContext(ctx), projectsTable, orderedIDs)
}

// Count returns the number of projects matching the filter.
func (r *ProjectRepo) Count(ctx context.Context, f domain.ProjectFilter) (int64, error) {
	var n int64
	if err := r.filtered(r.db.WithContext(ctx), f).
		Model(&model.Project{}).
		Count(&n).Error; err != nil {
		return 0, translate(err)
	}
	return n, nil
}

// DistinctTech returns every technology used by a published project, for the
// filter chips.
//
// unnest expands the text[] into rows so DISTINCT applies to individual entries
// rather than to whole arrays — without it, `{Go,React}` and `{Go,Vue}` are two
// distinct values and the chips would be nonsense.
func (r *ProjectRepo) DistinctTech(ctx context.Context) ([]string, error) {
	var tech []string
	err := r.db.WithContext(ctx).
		Raw(`
			SELECT DISTINCT unnest(tech_stack) AS tech
			FROM projects
			WHERE deleted_at IS NULL AND status = ?
			ORDER BY tech
		`, domain.ProjectPublished).
		Scan(&tech).Error
	if err != nil {
		return nil, translate(err)
	}
	if tech == nil {
		tech = []string{}
	}
	return tech, nil
}

// ---------------------------------------------------------------------------
// internals
// ---------------------------------------------------------------------------

// withAssociations preloads everything a detail page renders.
func (r *ProjectRepo) withAssociations(q *gorm.DB) *gorm.DB {
	return q.
		Preload("Category").
		Preload("CoverImage").
		// Ordered inside the preload, or the gallery renders in whatever order
		// Postgres returned the rows — which is not an order at all.
		Preload("Images", func(db *gorm.DB) *gorm.DB {
			return db.Order("project_images.sort_order ASC")
		}).
		Preload("Images.Media")
}

// filtered applies a ProjectFilter.
func (r *ProjectRepo) filtered(q *gorm.DB, f domain.ProjectFilter) *gorm.DB {
	q = q.Model(&model.Project{})

	// Unscoped lifts GORM's automatic soft-delete filter for the admin's
	// "include deleted" view. Public callers never set this flag, and
	// ProjectFilter's own comment says so — but the real guarantee is that the
	// public use case constructs the filter itself rather than accepting one.
	if f.IncludeDeleted {
		q = q.Unscoped()
	}

	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.CategoryID != nil {
		q = q.Where("category_id = ?", *f.CategoryID)
	}
	if f.CategorySlug != "" {
		// Subquery rather than a join: a join would need a DISTINCT to avoid
		// duplicating projects, and DISTINCT on the full row set is more
		// expensive than an index lookup on a small taxonomy table.
		q = q.Where("category_id = (SELECT id FROM categories WHERE slug = ? AND kind = ?)",
			f.CategorySlug, domain.CategoryProject)
	}
	if len(f.Tech) > 0 {
		// @> is "array contains all of", and it uses the GIN index on tech_stack.
		// Filtering with ANY(...) instead would mean "contains any of" and would
		// also not be indexable in the same way.
		q = q.Where("tech_stack @> ?", model.TextArray(f.Tech))
	}
	if f.Search != "" {
		// ILIKE over the fields an editor would search by name. The generated
		// tsvector on this table is tuned for the public search — stemmed, and
		// weighted towards the body — where an admin looking for "proctor" wants
		// a prefix match on the title.
		pattern := likePattern(f.Search)
		q = q.Where(
			`(title ILIKE ? ESCAPE '\' OR slug ILIKE ? ESCAPE '\' OR summary ILIKE ? ESCAPE '\' OR company ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern, pattern,
		)
	}
	if f.Featured != nil {
		q = q.Where("featured = ?", *f.Featured)
	}
	return q
}

// assertTableName keeps the raw-SQL table constant honest against the model, so a
// renamed table cannot leave DistinctTech querying something that no longer exists.
func init() {
	if got := (model.Project{}).TableName(); got != projectsTable {
		panic(fmt.Sprintf("postgres: projectsTable is %q but the model maps to %q", projectsTable, got))
	}
}
