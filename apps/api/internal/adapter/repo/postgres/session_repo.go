package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// SessionRepo implements domain.SessionRepository.
type SessionRepo struct {
	db *gorm.DB
}

// NewSessionRepo constructs the repository.
func NewSessionRepo(db *gorm.DB) *SessionRepo { return &SessionRepo{db: db} }

var _ domain.SessionRepository = (*SessionRepo)(nil)

// Create inserts a session.
func (r *SessionRepo) Create(ctx context.Context, s *domain.Session) error {
	if s.ID == uuid.Nil {
		s.ID = domain.NewID()
	}
	if s.FamilyID == uuid.Nil {
		s.FamilyID = domain.NewID()
	}
	row := model.SessionFromDomain(*s)

	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return translate(err)
	}
	s.CreatedAt, s.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// ByTokenHash loads a session by the hash of its refresh token.
func (r *SessionRepo) ByTokenHash(ctx context.Context, hash string) (*domain.Session, error) {
	var row model.Session
	if err := r.db.WithContext(ctx).First(&row, "token_hash = ?", hash).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// MarkUsed consumes a token during rotation.
//
// ── THE `used_at IS NULL` GUARD IS THE REUSE DETECTOR ──
//
// This is a compare-and-set, not a plain update. Two concurrent refreshes with
// the same token both read a usable session; without the guard both would mark it
// used and both would be issued a new token, which is precisely the split-session
// state rotation exists to prevent.
//
// With the guard, exactly one UPDATE affects a row. The loser gets ErrNotFound,
// which the use case reads as "this token was already consumed" — the reuse
// signal that revokes the whole family.
func (r *SessionRepo) MarkUsed(ctx context.Context, id uuid.UUID, at time.Time) error {
	res := r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ? AND used_at IS NULL AND revoked_at IS NULL", id).
		UpdateColumn("used_at", at)

	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// Revoke kills one session.
func (r *SessionRepo) Revoke(ctx context.Context, id uuid.UUID, at time.Time) error {
	res := r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("id = ? AND revoked_at IS NULL", id).
		UpdateColumn("revoked_at", at)

	if res.Error != nil {
		return translate(res.Error)
	}
	// No error for zero rows: revoking an already-revoked session is the
	// idempotent outcome a logout should have, not a failure to report.
	return nil
}

// RevokeFamily kills an entire rotation lineage.
//
// The response to detected token reuse. Revoking only the presented token would
// leave the attacker's already-rotated copy working — and since a legitimate user
// and an attacker are indistinguishable at this point, the only safe move is to
// end the lineage and make both re-authenticate.
func (r *SessionRepo) RevokeFamily(ctx context.Context, familyID uuid.UUID, at time.Time) error {
	err := r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("family_id = ? AND revoked_at IS NULL", familyID).
		UpdateColumn("revoked_at", at).Error
	if err != nil {
		return translate(err)
	}
	return nil
}

// RevokeAllForUser ends every session a user holds — "sign out everywhere".
func (r *SessionRepo) RevokeAllForUser(ctx context.Context, userID uuid.UUID, at time.Time) error {
	err := r.db.WithContext(ctx).
		Model(&model.Session{}).
		Where("user_id = ? AND revoked_at IS NULL", userID).
		UpdateColumn("revoked_at", at).Error
	if err != nil {
		return translate(err)
	}
	return nil
}

// ActiveForUser lists a user's live sessions, for the devices screen.
func (r *SessionRepo) ActiveForUser(ctx context.Context, userID uuid.UUID) ([]domain.Session, error) {
	var rows []model.Session
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND revoked_at IS NULL AND used_at IS NULL AND expires_at > now()", userID).
		Order("created_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}

	out := make([]domain.Session, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// DeleteExpired removes dead sessions, returning how many went.
//
// HARD delete, matching the schema's intent. The table churns — one row per
// refresh, so an active user generates dozens a day — and keeping the history
// would grow it without bound for data nobody reads.
//
// Consumed sessions are swept too, not only expired ones: a used token can never
// be presented again successfully, so the row's only remaining purpose is reuse
// detection, and that only matters within the token's own lifetime.
func (r *SessionRepo) DeleteExpired(ctx context.Context, before time.Time) (int64, error) {
	res := r.db.WithContext(ctx).
		Where("expires_at < ? OR revoked_at < ? OR used_at < ?", before, before, before).
		Delete(&model.Session{})

	if res.Error != nil {
		return 0, translate(res.Error)
	}
	return res.RowsAffected, nil
}
