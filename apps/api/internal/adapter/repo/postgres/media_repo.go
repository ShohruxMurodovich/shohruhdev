package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// MediaRepo implements domain.MediaRepository — the asset library.
type MediaRepo struct {
	db *gorm.DB
}

// NewMediaRepo constructs the repository.
func NewMediaRepo(db *gorm.DB) *MediaRepo { return &MediaRepo{db: db} }

var _ domain.MediaRepository = (*MediaRepo)(nil)

// Create records an asset.
//
// The row is written BEFORE the bytes exist in the bucket, because the upload is
// direct-to-storage: the API hands out a presigned URL and never sees the file.
// The row is what the client references while the PUT is still in flight, and the
// orphan sweep is what removes rows whose upload never landed.
func (r *MediaRepo) Create(ctx context.Context, m *domain.Media) error {
	if m.ID == uuid.Nil {
		m.ID = domain.NewID()
	}
	row := model.MediaFromDomain(*m)

	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return translate(err)
	}
	m.CreatedAt, m.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// Update writes the editable columns.
//
// Narrow on purpose. The key, bucket, checksum and size describe an object that
// exists in storage; rewriting them here would leave the row pointing at
// something that is not there. Alt text, caption and the measured dimensions are
// the only things an administrator — or the post-upload probe — has any business
// changing.
func (r *MediaRepo) Update(ctx context.Context, m *domain.Media) error {
	row := model.MediaFromDomain(*m)
	res := r.db.WithContext(ctx).
		Model(&model.Media{}).
		Where("id = ?", m.ID).
		Select("alt", "caption", "width", "height", "blur_data_url", "original_name").
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

/*
MarkVerified records what the uploaded content turned out to be.

The only place size_bytes and checksum are ever written after creation. Update's
column list excludes them because they describe an object that exists in storage,
and a general updater that could change them could point a row at bytes that are
not there.

Guarded on `checksum = ”`. Verification runs once; a second attempt on an
already-verified row affects nothing and reports ErrNotFound, which is what stops
a replayed complete-upload call from overwriting a good checksum — the difference
between "this row is unverified" and "somebody is re-verifying it" is exactly the
condition in the WHERE clause.

Not on the port: only the media use case, at exactly one moment, may call this.
*/
func (r *MediaRepo) MarkVerified(ctx context.Context, id uuid.UUID, v domain.MediaVerification) error {
	if v.Checksum == "" {
		// An empty checksum is the unverified marker. Writing one would mark the
		// row verified while leaving it indistinguishable from a pending upload.
		return domain.NewValidationError(domain.FieldError{
			Field: "checksum", Message: "must not be empty",
		})
	}

	res := r.db.WithContext(ctx).
		Model(&model.Media{}).
		Where("id = ? AND checksum = ''", id).
		UpdateColumns(map[string]any{
			"checksum":      v.Checksum,
			"size_bytes":    v.SizeBytes,
			"width":         v.Width,
			"height":        v.Height,
			"blur_data_url": v.BlurDataURL,
			"updated_at":    gorm.Expr("now()"),
		})
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// SoftDelete hides an asset without removing the object.
//
// The bytes stay in the bucket. A soft-deleted image may still be referenced by a
// published post — deleting the object at the same moment would replace it with a
// broken image on a live page, and the row is the only record of which object to
// remove later. Purging both is the sweep's job, once nothing references it.
func (r *MediaRepo) SoftDelete(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Media{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ByID loads one asset.
func (r *MediaRepo) ByID(ctx context.Context, id uuid.UUID) (*domain.Media, error) {
	var row model.Media
	if err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// ByChecksum finds an existing upload of identical content.
//
// The empty checksum is not a lookup key. It means "not yet computed", and the
// partial index excludes it for the same reason — matching on it would make every
// in-flight upload a duplicate of every other.
func (r *MediaRepo) ByChecksum(ctx context.Context, checksum string) (*domain.Media, error) {
	if checksum == "" {
		return nil, domain.ErrNotFound
	}
	var row model.Media
	if err := r.db.WithContext(ctx).
		Where("checksum = ?", checksum).
		Order("created_at ASC").
		First(&row).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// List returns a filtered page of the library.
func (r *MediaRepo) List(ctx context.Context, f domain.MediaFilter, p domain.PageRequest) (domain.Page[domain.Media], error) {
	var zero domain.Page[domain.Media]

	total, err := r.Count(ctx, f)
	if err != nil {
		return zero, err
	}
	if total == 0 {
		return domain.NewPage([]domain.Media{}, p, 0), nil
	}

	q := applySort(r.filtered(r.db.WithContext(ctx), f), p.Sort, "created_at DESC")
	q = applyPage(q, p)

	var rows []model.Media
	if err := q.Find(&rows).Error; err != nil {
		return zero, translate(err)
	}
	items := make([]domain.Media, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.ToDomain())
	}
	return domain.NewPage(items, p, total), nil
}

// Count returns how many assets match the filter.
func (r *MediaRepo) Count(ctx context.Context, f domain.MediaFilter) (int64, error) {
	var n int64
	if err := r.filtered(r.db.WithContext(ctx), f).Count(&n).Error; err != nil {
		return 0, translate(err)
	}
	return n, nil
}

/*
Orphaned finds assets nothing references, for the cleanup job.

Uploads abandoned mid-flow are normal — a browser tab closed during the PUT, a
user who picked the wrong file — and without a sweep they accumulate in the
bucket forever, paying storage for bytes nobody can reach.

The `before` cutoff is what makes this safe. An asset uploaded thirty seconds ago
is unreferenced because the editor has not saved yet, not because it is garbage;
a sweep with no grace period would delete assets out from under an open form.

NOT EXISTS against each referencing column rather than a LEFT JOIN chain: the
joins would multiply rows before the filter and force a DISTINCT, and each
subquery can stop at the first match.
*/
func (r *MediaRepo) Orphaned(ctx context.Context, before time.Time, limit int) ([]domain.Media, error) {
	if limit <= 0 {
		limit = 100
	}

	var rows []model.Media
	err := r.db.WithContext(ctx).
		// Unscoped: a soft-deleted row is exactly what the sweep wants to find,
		// because its object is still occupying the bucket.
		Unscoped().
		Model(&model.Media{}).
		Where("media.created_at < ?", before).
		Where(`NOT EXISTS (SELECT 1 FROM project_images pi WHERE pi.media_id = media.id)`).
		// A soft-deleted post still counts as a reference: restoring it must not
		// find its cover image gone. Only a purge frees the asset.
		Where(`NOT EXISTS (SELECT 1 FROM projects p WHERE p.cover_image_id = media.id)`).
		Where(`NOT EXISTS (SELECT 1 FROM blog_posts b WHERE b.cover_image_id = media.id)`).
		Order("media.created_at ASC").
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}

	out := make([]domain.Media, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// Purge removes the row permanently, freeing its key under the partial unique
// index. Called by the sweep after the object itself has been deleted — in that
// order, so a failure leaves a row pointing at nothing (recoverable, and visible)
// rather than an object with no row (invisible, and paid for forever).
//
// Not on the port: only the cleanup job has any business calling it.
func (r *MediaRepo) Purge(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Unscoped().Delete(&model.Media{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// TotalBytes reports how much storage the live library occupies, for the
// dashboard. Not on the port — it answers a reporting question, not a
// persistence one.
func (r *MediaRepo) TotalBytes(ctx context.Context) (int64, error) {
	var total *int64
	if err := r.db.WithContext(ctx).
		Model(&model.Media{}).
		Select("SUM(size_bytes)").
		Scan(&total).Error; err != nil {
		return 0, translate(err)
	}
	// SUM over no rows is NULL, not 0. Scanning that into a bare int64 fails;
	// scanning into a pointer and defaulting here is what makes an empty library
	// report zero instead of erroring.
	if total == nil {
		return 0, nil
	}
	return *total, nil
}

func (r *MediaRepo) filtered(q *gorm.DB, f domain.MediaFilter) *gorm.DB {
	q = q.Model(&model.Media{})

	if f.IncludeDeleted {
		q = q.Unscoped()
	}
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	if f.UploadedByID != nil {
		q = q.Where("uploaded_by_id = ?", *f.UploadedByID)
	}
	if f.Search != "" {
		// Searches the human-facing fields only. The key is server-generated and
		// contains a UUID, so matching on it would return nothing a person could
		// have typed.
		pattern := likePattern(f.Search)
		q = q.Where(
			`(original_name ILIKE ? ESCAPE '\' OR alt ILIKE ? ESCAPE '\' OR caption ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern,
		)
	}
	return q
}
