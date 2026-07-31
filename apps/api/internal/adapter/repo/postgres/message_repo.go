package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// MessageRepo implements domain.MessageRepository — the contact-form inbox.
type MessageRepo struct {
	db *gorm.DB
}

// NewMessageRepo constructs the repository.
func NewMessageRepo(db *gorm.DB) *MessageRepo { return &MessageRepo{db: db} }

var _ domain.MessageRepository = (*MessageRepo)(nil)

// Create stores a submission.
func (r *MessageRepo) Create(ctx context.Context, m *domain.Message) error {
	if m.ID == uuid.Nil {
		m.ID = domain.NewID()
	}
	if m.Status == "" {
		m.Status = domain.MessageNew
	}
	row := model.MessageFromDomain(*m)

	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return translate(err)
	}
	m.CreatedAt, m.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// Update writes the admin-editable columns.
//
// Deliberately narrow. The message body, sender and headers are a record of what
// somebody actually sent, and nothing in the admin should be able to rewrite them —
// only triage state, notes and delivery status.
func (r *MessageRepo) Update(ctx context.Context, m *domain.Message) error {
	row := model.MessageFromDomain(*m)
	res := r.db.WithContext(ctx).
		Model(&model.Message{}).
		Where("id = ?", m.ID).
		Select("status", "notes", "email_sent", "email_error", "spam_score", "spam_reason").
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// SoftDelete moves a message to the bin.
func (r *MessageRepo) SoftDelete(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Message{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ByID loads one message.
func (r *MessageRepo) ByID(ctx context.Context, id uuid.UUID) (*domain.Message, error) {
	var row model.Message
	if err := r.db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// List returns a filtered page of the inbox.
func (r *MessageRepo) List(ctx context.Context, f domain.MessageFilter, p domain.PageRequest) (domain.Page[domain.Message], error) {
	var zero domain.Page[domain.Message]

	total, err := r.CountUnfiltered(ctx, f)
	if err != nil {
		return zero, err
	}
	if total == 0 {
		return domain.NewPage([]domain.Message{}, p, 0), nil
	}

	q := applySort(r.filtered(r.db.WithContext(ctx), f), p.Sort, "created_at DESC")
	q = applyPage(q, p)

	var rows []model.Message
	if err := q.Find(&rows).Error; err != nil {
		return zero, translate(err)
	}
	items := make([]domain.Message, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.ToDomain())
	}
	return domain.NewPage(items, p, total), nil
}

// CountUnfiltered returns the number of messages matching the filter.
//
// Named to avoid colliding with the port's CountUnread, which answers a different
// question and takes no filter.
func (r *MessageRepo) CountUnfiltered(ctx context.Context, f domain.MessageFilter) (int64, error) {
	var n int64
	if err := r.filtered(r.db.WithContext(ctx), f).Count(&n).Error; err != nil {
		return 0, translate(err)
	}
	return n, nil
}

// CountUnread returns the badge count for the admin sidebar.
func (r *MessageRepo) CountUnread(ctx context.Context) (int64, error) {
	var n int64
	if err := r.db.WithContext(ctx).
		Model(&model.Message{}).
		Where("status = ?", domain.MessageNew).
		Count(&n).Error; err != nil {
		return 0, translate(err)
	}
	return n, nil
}

// CountRecentByIPHash supports per-sender rate limiting.
//
// This complements the per-IP middleware rather than duplicating it. The middleware
// bucket is in Redis and resets when Redis does; this counts what actually landed in
// the table, which is the number that matters for "has this person already sent me
// five messages this hour".
func (r *MessageRepo) CountRecentByIPHash(ctx context.Context, ipHash string, since time.Time) (int64, error) {
	if ipHash == "" {
		return 0, nil
	}
	var n int64
	// Unscoped: a submission that was soft-deleted as spam still counts against
	// the sender. Otherwise deleting spam would refill the abuser's quota.
	if err := r.db.WithContext(ctx).
		Unscoped().
		Model(&model.Message{}).
		Where("ip_hash = ? AND created_at >= ?", ipHash, since).
		Count(&n).Error; err != nil {
		return 0, translate(err)
	}
	return n, nil
}

func (r *MessageRepo) filtered(q *gorm.DB, f domain.MessageFilter) *gorm.DB {
	q = q.Model(&model.Message{})

	if f.IncludeDeleted {
		q = q.Unscoped()
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if !f.IncludeSpam {
		q = q.Where("status <> ?", domain.MessageSpam)
	}
	if f.Search != "" {
		// ILIKE with the wildcards escaped. The GIN full-text index on this table
		// is for the admin's phrase search; this substring form is what an inbox
		// filter box wants, where "shoh" should match "Shohrux".
		pattern := likePattern(f.Search)
		q = q.Where(
			`(name ILIKE ? ESCAPE '\' OR email ILIKE ? ESCAPE '\' OR subject ILIKE ? ESCAPE '\' OR body ILIKE ? ESCAPE '\')`,
			pattern, pattern, pattern, pattern,
		)
	}
	return q
}
