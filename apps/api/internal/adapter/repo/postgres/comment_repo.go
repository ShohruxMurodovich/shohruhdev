package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// CommentRepo implements domain.CommentRepository.
type CommentRepo struct {
	db *gorm.DB
}

// NewCommentRepo constructs the repository.
func NewCommentRepo(db *gorm.DB) *CommentRepo { return &CommentRepo{db: db} }

var _ domain.CommentRepository = (*CommentRepo)(nil)

// Create inserts a comment.
func (r *CommentRepo) Create(ctx context.Context, c *domain.Comment) error {
	if c.ID == uuid.Nil {
		c.ID = domain.NewID()
	}
	row := model.CommentFromDomain(*c)

	if err := r.db.WithContext(ctx).
		Omit(clause.Associations).
		Create(&row).Error; err != nil {
		return translate(err)
	}
	c.CreatedAt, c.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpdateStatus moves a comment through moderation.
//
// Only the status column is written. A moderation action must not be able to edit
// the body — an approved comment has to be the text the author actually wrote, or
// the approval means nothing.
func (r *CommentRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.CommentStatus) error {
	res := r.db.WithContext(ctx).
		Model(&model.Comment{}).
		Where("id = ?", id).
		Update("status", status)

	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// SoftDelete hides a comment, keeping it for moderation history.
func (r *CommentRepo) SoftDelete(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Comment{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ByID loads one comment.
func (r *CommentRepo) ByID(ctx context.Context, id uuid.UUID) (*domain.Comment, error) {
	var row model.Comment
	if err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// ThreadForPost returns approved comments as a one-level tree.
//
// One flat query, assembled in Go. A recursive CTE or a preload per parent would
// both work and both cost more: the thread is bounded, one level deep, and read on
// every article view.
func (r *CommentRepo) ThreadForPost(ctx context.Context, postID uuid.UUID) ([]domain.Comment, error) {
	var rows []model.Comment
	err := r.db.WithContext(ctx).
		Where("post_id = ? AND status = ?", postID, domain.CommentApproved).
		Order("created_at ASC").
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}

	// Two passes. The first indexes every root by ID; the second attaches replies.
	// Ordering by created_at ASC guarantees a parent is seen before its replies
	// only when the parent is older — which is enforced by the fact that a reply
	// cannot exist before the comment it answers.
	roots := make([]domain.Comment, 0, len(rows))
	index := make(map[uuid.UUID]int, len(rows))

	for _, row := range rows {
		if row.ParentID == nil {
			index[row.ID] = len(roots)
			roots = append(roots, row.ToDomain())
		}
	}
	for _, row := range rows {
		if row.ParentID == nil {
			continue
		}
		pos, ok := index[*row.ParentID]
		if !ok {
			// The parent exists but is not approved, or was deleted. The reply is
			// dropped rather than promoted to a root: a reply shown without the
			// comment it answers reads as a non-sequitur, and promoting it would
			// leak that a hidden comment exists.
			continue
		}
		roots[pos].Replies = append(roots[pos].Replies, row.ToDomain())
	}

	return roots, nil
}

// List returns a page of comments in one moderation state, newest first.
//
// An empty status returns every state, which is the "all" tab of the queue.
func (r *CommentRepo) List(ctx context.Context, status domain.CommentStatus, p domain.PageRequest) (domain.Page[domain.Comment], error) {
	var zero domain.Page[domain.Comment]

	q := r.db.WithContext(ctx).Model(&model.Comment{})
	if status != "" {
		q = q.Where("status = ?", status)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return zero, translate(err)
	}
	if total == 0 {
		return domain.NewPage([]domain.Comment{}, p, 0), nil
	}

	var rows []model.Comment
	err := q.Order("created_at DESC").
		Limit(p.Limit()).
		Offset(p.Offset()).
		Find(&rows).Error
	if err != nil {
		return zero, translate(err)
	}

	items := make([]domain.Comment, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.ToDomain())
	}
	return domain.NewPage(items, p, total), nil
}

// CountPending returns the size of the moderation queue, for the admin badge.
func (r *CommentRepo) CountPending(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).
		Model(&model.Comment{}).
		Where("status = ?", domain.CommentPending).
		Count(&n).Error
	if err != nil {
		return 0, translate(err)
	}
	return n, nil
}

// CountRecentByIPHash counts a commenter's recent submissions.
//
// Unscoped: a comment that was soft-deleted for being abusive still counts against
// its author's quota. Excluding it would mean deleting spam quietly resets the
// spammer's budget.
func (r *CommentRepo) CountRecentByIPHash(ctx context.Context, ipHash string, since time.Time) (int64, error) {
	if ipHash == "" {
		return 0, nil
	}
	var n int64
	err := r.db.WithContext(ctx).
		Unscoped().
		Model(&model.Comment{}).
		Where("ip_hash = ? AND created_at >= ?", ipHash, since).
		Count(&n).Error
	if err != nil {
		return 0, translate(err)
	}
	return n, nil
}
