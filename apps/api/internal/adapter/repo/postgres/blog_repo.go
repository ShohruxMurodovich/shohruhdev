package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// BlogRepo implements domain.BlogRepository.
type BlogRepo struct {
	db *gorm.DB
}

// NewBlogRepo constructs the repository.
func NewBlogRepo(db *gorm.DB) *BlogRepo { return &BlogRepo{db: db} }

var _ domain.BlogRepository = (*BlogRepo)(nil)

// blogPostsTable is the table name, used by the raw-SQL paths.
const blogPostsTable = "blog_posts"

// writableColumns is every column a post write may set.
//
// view_count and comment_count are absent on purpose. view_count moves through
// IncrementViews with an atomic expression, and comment_count is maintained by
// trg_comments_count — including either here would let a stale entity loaded a
// minute ago overwrite a counter the database has since recalculated.
var writableColumns = []string{
	"slug", "title", "excerpt", "body",
	"format", "source", "file_path",
	"author_id", "category_id", "cover_image_id",
	"status", "published_at", "reading_minutes", "featured",
	"meta_title", "meta_description",
}

// Create inserts a post.
func (r *BlogRepo) Create(ctx context.Context, p *domain.BlogPost) error {
	if p.ID == uuid.Nil {
		p.ID = domain.NewID()
	}
	row := model.BlogPostFromDomain(*p)

	if err := r.db.WithContext(ctx).
		Omit(clause.Associations).
		Create(&row).Error; err != nil {
		return translate(err)
	}
	p.CreatedAt, p.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpsertBySlug inserts a post, or updates the live row with that slug.
//
// Not on the port — the seed and the MDX sync use it directly, which is what makes
// both safe to re-run. TargetWhere is required because the uniqueness constraint is
// a PARTIAL index (`WHERE deleted_at IS NULL`) and Postgres will not infer one from
// a bare ON CONFLICT (slug).
func (r *BlogRepo) UpsertBySlug(ctx context.Context, p *domain.BlogPost) error {
	if p.ID == uuid.Nil {
		p.ID = domain.NewID()
	}
	row := model.BlogPostFromDomain(*p)

	err := r.db.WithContext(ctx).
		Omit(clause.Associations).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "slug"}},
			TargetWhere: clause.Where{
				Exprs: []clause.Expression{clause.Expr{SQL: "deleted_at IS NULL"}},
			},
			// slug is the conflict target, so it is not in the assignment list.
			DoUpdates: clause.AssignmentColumns(writableColumns[1:]),
		}).
		Create(&row).Error
	if err != nil {
		return translate(err)
	}

	// Read the surviving row's ID back. On a conflict the pre-existing row wins,
	// and the caller needs its real ID to attach tags to the right post rather
	// than to the ID this call happened to generate.
	var existing model.BlogPost
	if err := r.db.WithContext(ctx).
		Select("id", "created_at", "updated_at").
		First(&existing, "slug = ?", p.Slug).Error; err != nil {
		return translate(err)
	}
	p.ID = existing.ID
	p.CreatedAt, p.UpdatedAt = existing.CreatedAt, existing.UpdatedAt
	return nil
}

// FileSourced returns every post whose body lives in a git-tracked file.
//
// Not on the port — the MDX sync uses it to find rows whose file has been deleted
// since the last run. Without it a removed .mdx file leaves a published row behind
// whose article body no longer exists anywhere, and the page 404s from the
// filesystem read while the listing still advertises it.
func (r *BlogRepo) FileSourced(ctx context.Context) ([]domain.BlogPost, error) {
	var rows []model.BlogPost
	err := r.db.WithContext(ctx).
		Select("id", "slug", "file_path", "status", "title").
		Where("source = ?", domain.SourceFile).
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}

	out := make([]domain.BlogPost, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// SetStatus changes only a post's publication state.
//
// Not on the port, and deliberately narrower than Update: the MDX sync uses it to
// archive an orphaned post, and a full Update would rewrite the body and title from
// a partially-loaded entity.
func (r *BlogRepo) SetStatus(ctx context.Context, id uuid.UUID, status domain.PostStatus) error {
	res := r.db.WithContext(ctx).
		Model(&model.BlogPost{}).
		Where("id = ?", id).
		Update("status", status)

	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// Update replaces every mutable column on an existing post.
func (r *BlogRepo) Update(ctx context.Context, p *domain.BlogPost) error {
	row := model.BlogPostFromDomain(*p)

	res := r.db.WithContext(ctx).
		Model(&model.BlogPost{}).
		Where("id = ?", p.ID).
		Omit(clause.Associations).
		Select(writableColumns).
		Updates(&row)

	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// SoftDelete sets deleted_at, keeping the slug reserved until Purge frees it.
func (r *BlogRepo) SoftDelete(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.BlogPost{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// Restore clears deleted_at. Unscoped is mandatory — GORM's automatic
// `deleted_at IS NULL` filter would exclude the very row being restored.
func (r *BlogRepo) Restore(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Unscoped().
		Model(&model.BlogPost{}).
		Where("id = ?", id).
		Update("deleted_at", nil)

	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// Purge deletes the row permanently, freeing the slug.
//
// blog_post_tags and comments are ON DELETE CASCADE, so both go with it. That is
// the intended behaviour for a purge: the alternative is orphaned comment rows
// pointing at a post that no longer exists.
func (r *BlogRepo) Purge(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Unscoped().Delete(&model.BlogPost{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ByID loads one post with its associations.
func (r *BlogRepo) ByID(ctx context.Context, id uuid.UUID) (*domain.BlogPost, error) {
	var row model.BlogPost
	if err := r.withAssociations(r.db.WithContext(ctx)).
		First(&row, "id = ?", id).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// BySlug loads one post by slug. The column is citext, so the match is
// case-insensitive in the database rather than through a lower() that would
// discard the index.
func (r *BlogRepo) BySlug(ctx context.Context, slug string) (*domain.BlogPost, error) {
	var row model.BlogPost
	if err := r.withAssociations(r.db.WithContext(ctx)).
		First(&row, "slug = ?", slug).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// List returns a filtered, sorted page of posts.
func (r *BlogRepo) List(ctx context.Context, f domain.BlogFilter, p domain.PageRequest) (domain.Page[domain.BlogPost], error) {
	var zero domain.Page[domain.BlogPost]

	total, err := r.Count(ctx, f)
	if err != nil {
		return zero, err
	}
	if total == 0 {
		return domain.NewPage([]domain.BlogPost{}, p, 0), nil
	}

	q := r.filtered(r.db.WithContext(ctx), f)
	// Tags ARE preloaded for the list, unlike a project's images: the card renders
	// them, and GORM's many2many preload is a single IN query over the join table
	// rather than one query per post.
	//
	// Body is not selected. A listing of twenty posts would otherwise ship twenty
	// full article bodies — the single largest column — that no card renders.
	q = q.Omit("body").Preload("Category").Preload("CoverImage").Preload("Tags")

	q = applySort(q, p.Sort, "published_at DESC NULLS LAST, created_at DESC")
	q = applyPage(q, p)

	var rows []model.BlogPost
	if err := q.Find(&rows).Error; err != nil {
		return zero, translate(err)
	}

	items := make([]domain.BlogPost, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.ToDomain())
	}
	return domain.NewPage(items, p, total), nil
}

// Featured returns published, featured posts.
func (r *BlogRepo) Featured(ctx context.Context, limit int) ([]domain.BlogPost, error) {
	return r.publicList(ctx, limit, 3, func(q *gorm.DB) *gorm.DB {
		return q.Where("featured")
	})
}

// Latest returns the most recently published posts.
func (r *BlogRepo) Latest(ctx context.Context, limit int) ([]domain.BlogPost, error) {
	return r.publicList(ctx, limit, 5, nil)
}

// Slugs returns every publicly visible slug, for generateStaticParams, the sitemap
// and the RSS feed.
//
// Scheduled posts are excluded by the published_at bound: a slug prerendered before
// its publication time would be a 404 that the build had already committed to.
func (r *BlogRepo) Slugs(ctx context.Context) ([]string, error) {
	var slugs []string
	err := r.publicScope(r.db.WithContext(ctx)).
		Order("published_at DESC").
		Pluck("slug", &slugs).Error
	if err != nil {
		return nil, translate(err)
	}
	if slugs == nil {
		slugs = []string{}
	}
	return slugs, nil
}

// Related finds published posts sharing tags with the given post, most overlap
// first.
//
// Ranked by the number of shared tags rather than returning any post that shares
// one: "also tagged Go" is a weak relation, "also tagged Go, Postgres and
// architecture" is a strong one, and a reader should be offered the second.
func (r *BlogRepo) Related(ctx context.Context, postID uuid.UUID, limit int) ([]domain.BlogPost, error) {
	if limit <= 0 || limit > domain.MaxPerPage {
		limit = 3
	}

	var ids []uuid.UUID
	err := r.db.WithContext(ctx).
		Raw(`
			SELECT other.post_id
			FROM blog_post_tags other
			JOIN blog_post_tags mine ON mine.tag_id = other.tag_id AND mine.post_id = ?
			JOIN blog_posts p ON p.id = other.post_id
			WHERE other.post_id <> ?
			  AND p.deleted_at IS NULL
			  AND p.status = ?
			  AND p.published_at IS NOT NULL
			  AND p.published_at <= now()
			GROUP BY other.post_id
			ORDER BY count(*) DESC, max(p.published_at) DESC
			LIMIT ?
		`, postID, postID, domain.PostPublished, limit).
		Scan(&ids).Error
	if err != nil {
		return nil, translate(err)
	}
	if len(ids) == 0 {
		return []domain.BlogPost{}, nil
	}

	var rows []model.BlogPost
	err = r.db.WithContext(ctx).
		Omit("body").
		Preload("Category").
		Preload("CoverImage").
		Preload("Tags").
		Where("id IN ?", ids).
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}

	// Re-sorted into the ranked order. `WHERE id IN (...)` returns rows in
	// whatever order the plan produced, which would discard the ranking the
	// query above just computed.
	byID := make(map[uuid.UUID]domain.BlogPost, len(rows))
	for _, row := range rows {
		byID[row.ID] = row.ToDomain()
	}
	out := make([]domain.BlogPost, 0, len(ids))
	for _, id := range ids {
		if post, ok := byID[id]; ok {
			out = append(out, post)
		}
	}
	return out, nil
}

// IncrementViews bumps the view counter.
//
// UpdateColumn skips GORM's automatic updated_at handling, and the database-side
// trigger carries the old updated_at forward for a counter-only write — so reading a
// post does not advertise a content change to the sitemap. See migrations
// 20260801090600 and 20260801090700.
func (r *BlogRepo) IncrementViews(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).
		Model(&model.BlogPost{}).
		Where("id = ?", id).
		UpdateColumn("view_count", gorm.Expr("view_count + 1"))

	if res.Error != nil {
		return translate(res.Error)
	}
	// Zero rows is not an error: a view recorded against a post deleted a moment
	// ago is not worth failing a request over.
	return nil
}

// ReplaceTags swaps a post's tags for the supplied set, atomically.
func (r *BlogRepo) ReplaceTags(ctx context.Context, postID uuid.UUID, tagIDs []uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Delete-then-insert rather than a diff. The set is a handful of rows and
		// the join table has no payload columns, so a diff would be more code for
		// an identical result.
		//
		// Both statements fire trg_blog_post_tags_count, which keeps
		// blog_tags.post_count correct without the application tracking it.
		if err := tx.Exec(`DELETE FROM blog_post_tags WHERE post_id = ?`, postID).Error; err != nil {
			return translate(err)
		}
		if len(tagIDs) == 0 {
			return nil
		}

		// Deduplicated: the join table's primary key is (post_id, tag_id), so a
		// repeated ID would abort the whole insert on a constraint violation.
		seen := make(map[uuid.UUID]struct{}, len(tagIDs))
		for _, tagID := range tagIDs {
			if _, dup := seen[tagID]; dup {
				continue
			}
			seen[tagID] = struct{}{}
			if err := tx.Exec(
				`INSERT INTO blog_post_tags (post_id, tag_id) VALUES (?, ?)`,
				postID, tagID,
			).Error; err != nil {
				return translate(err)
			}
		}
		return nil
	})
}

// Count returns the number of posts matching the filter.
func (r *BlogRepo) Count(ctx context.Context, f domain.BlogFilter) (int64, error) {
	var n int64
	if err := r.filtered(r.db.WithContext(ctx), f).
		Model(&model.BlogPost{}).
		Count(&n).Error; err != nil {
		return 0, translate(err)
	}
	return n, nil
}

// DuePublish returns scheduled posts whose time has arrived.
func (r *BlogRepo) DuePublish(ctx context.Context, now time.Time, limit int) ([]domain.BlogPost, error) {
	if limit <= 0 || limit > domain.MaxPerPage {
		limit = domain.MaxPerPage
	}

	var rows []model.BlogPost
	err := r.db.WithContext(ctx).
		Omit("body").
		Where("status = ? AND published_at IS NOT NULL AND published_at <= ?",
			domain.PostScheduled, now).
		Order("published_at ASC").
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}

	out := make([]domain.BlogPost, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// MarkPublished flips scheduled posts to published.
//
// The status guard in the WHERE clause is not redundant with DuePublish's filter.
// Between the two calls an operator may have moved a post back to draft, and
// publishing it anyway would override a deliberate decision with a stale list.
func (r *BlogRepo) MarkPublished(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	err := r.db.WithContext(ctx).
		Model(&model.BlogPost{}).
		Where("id IN ? AND status = ?", ids, domain.PostScheduled).
		Update("status", domain.PostPublished).Error
	if err != nil {
		return translate(err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// internals
// ---------------------------------------------------------------------------

// withAssociations preloads everything an article page renders.
func (r *BlogRepo) withAssociations(q *gorm.DB) *gorm.DB {
	return q.
		Preload("Category").
		Preload("CoverImage").
		Preload("Tags", func(db *gorm.DB) *gorm.DB {
			return db.Order("blog_tags.name ASC")
		})
}

// publicScope narrows a query to posts an anonymous visitor may see.
//
// The published_at bound is what makes the scheduled state mean anything: without
// it a post scheduled for next week is already served the moment it is saved.
func (r *BlogRepo) publicScope(q *gorm.DB) *gorm.DB {
	return q.Model(&model.BlogPost{}).
		Where("status = ? AND published_at IS NOT NULL AND published_at <= now()",
			domain.PostPublished)
}

// publicList runs a bounded public query shared by Featured and Latest.
func (r *BlogRepo) publicList(ctx context.Context, limit, fallback int, narrow func(*gorm.DB) *gorm.DB) ([]domain.BlogPost, error) {
	if limit <= 0 || limit > domain.MaxPerPage {
		limit = fallback
	}

	q := r.publicScope(r.db.WithContext(ctx)).
		Omit("body").
		Preload("Category").
		Preload("CoverImage").
		Preload("Tags")
	if narrow != nil {
		q = narrow(q)
	}

	var rows []model.BlogPost
	if err := q.Order("published_at DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, translate(err)
	}

	out := make([]domain.BlogPost, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// filtered applies a BlogFilter.
func (r *BlogRepo) filtered(q *gorm.DB, f domain.BlogFilter) *gorm.DB {
	q = q.Model(&model.BlogPost{})

	if f.IncludeDeleted {
		q = q.Unscoped()
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Search != "" {
		pattern := likePattern(f.Search)
		q = q.Where(
			`(title ILIKE ? ESCAPE '\' OR slug ILIKE ? ESCAPE '\' OR excerpt ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern,
		)
	}
	if f.PublishedBefore != nil {
		q = q.Where("published_at IS NOT NULL AND published_at <= ?", *f.PublishedBefore)
	}
	if f.CategoryID != nil {
		q = q.Where("category_id = ?", *f.CategoryID)
	}
	if f.CategorySlug != "" {
		q = q.Where("category_id = (SELECT id FROM categories WHERE slug = ? AND kind = ?)",
			f.CategorySlug, domain.CategoryBlog)
	}
	if f.AuthorID != nil {
		q = q.Where("author_id = ?", *f.AuthorID)
	}
	if f.Featured != nil {
		q = q.Where("featured = ?", *f.Featured)
	}

	if tags := uniqueStrings(f.TagSlugs); len(tags) > 0 {
		// Intersection, not union: several tags narrow the result rather than
		// widening it, matching how the project tech chips already behave. The
		// HAVING count is what turns "has any of these tags" into "has all of
		// them".
		//
		// Deduplicated HERE rather than trusting the caller, because the count and
		// the slug list have to agree: `?tag=go&tag=go` would otherwise ask for two
		// distinct matching tags where only one exists, and the query would
		// correctly — and uselessly — return nothing.
		//
		// A subquery rather than a join, because joining the tag table would
		// duplicate a post per matching tag and force a DISTINCT over the full
		// row set.
		q = q.Where(`id IN (
			SELECT pt.post_id
			FROM blog_post_tags pt
			JOIN blog_tags t ON t.id = pt.tag_id
			WHERE t.slug IN ?
			GROUP BY pt.post_id
			HAVING count(DISTINCT t.slug) = ?
		)`, tags, len(tags))
	}

	return q
}

// assertBlogTableName keeps the raw-SQL table constant honest against the model.
func init() {
	if got := (model.BlogPost{}).TableName(); got != blogPostsTable {
		panic(fmt.Sprintf("postgres: blogPostsTable is %q but the model maps to %q",
			blogPostsTable, got))
	}
}
