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

// UserRepo implements domain.UserRepository.
type UserRepo struct {
	db *gorm.DB
}

// NewUserRepo constructs the repository.
func NewUserRepo(db *gorm.DB) *UserRepo { return &UserRepo{db: db} }

var _ domain.UserRepository = (*UserRepo)(nil)

// writableUserColumns is every column a user write may set.
//
// password_hash is ABSENT. It moves only through SetPassword, so a general
// Update built from a DTO — which has no password field — cannot blank it. A
// user edited in the admin panel keeps their credentials.
var writableUserColumns = []string{
	"email", "name", "avatar_url", "github_id", "google_id", "is_active",
}

// Create inserts a user.
func (r *UserRepo) Create(ctx context.Context, u *domain.User) error {
	if u.ID == uuid.Nil {
		u.ID = domain.NewID()
	}
	row := model.UserFromDomain(*u)

	if err := r.db.WithContext(ctx).
		Omit(clause.Associations).
		Create(&row).Error; err != nil {
		return translate(err)
	}
	u.CreatedAt, u.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// Update replaces a user's mutable columns.
func (r *UserRepo) Update(ctx context.Context, u *domain.User) error {
	row := model.UserFromDomain(*u)

	res := r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", u.ID).
		Omit(clause.Associations).
		Select(writableUserColumns).
		Updates(&row)

	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// SetPassword writes a new hash.
//
// Separate from Update on purpose: a password change is a distinct action with
// distinct authorisation, and routing it through the general updater would mean
// every caller of Update could silently change credentials.
func (r *UserRepo) SetPassword(ctx context.Context, id uuid.UUID, hash string) error {
	res := r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", id).
		Update("password_hash", hash)

	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// SoftDelete deactivates a user, keeping the row.
func (r *UserRepo) SoftDelete(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.User{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ByID loads one user with roles.
func (r *UserRepo) ByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return r.one(ctx, "id = ?", id)
}

// ByEmail loads one user by address.
//
// The column is citext, so the match is case-insensitive in the database —
// Alice@example.com and alice@example.com are one account, which is what every
// user expects and what the partial unique index enforces.
func (r *UserRepo) ByEmail(ctx context.Context, email string) (*domain.User, error) {
	return r.one(ctx, "email = ?", email)
}

// ByGitHubID loads one user by their GitHub identity.
func (r *UserRepo) ByGitHubID(ctx context.Context, githubID string) (*domain.User, error) {
	return r.one(ctx, "github_id = ?", githubID)
}

// ByGoogleID loads one user by their Google identity.
func (r *UserRepo) ByGoogleID(ctx context.Context, googleID string) (*domain.User, error) {
	return r.one(ctx, "google_id = ?", googleID)
}

func (r *UserRepo) one(ctx context.Context, where string, args ...any) (*domain.User, error) {
	var row model.User
	// Where(...).First(&row) rather than First(&row, where, args...): GORM's
	// variadic conditions on First are not spreadable, so passing `args...`
	// through does not compile.
	if err := r.db.WithContext(ctx).
		Preload("Roles").
		Where(where, args...).
		First(&row).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// List returns a page of users.
func (r *UserRepo) List(ctx context.Context, p domain.PageRequest) (domain.Page[domain.User], error) {
	var zero domain.Page[domain.User]

	var total int64
	if err := r.db.WithContext(ctx).Model(&model.User{}).Count(&total).Error; err != nil {
		return zero, translate(err)
	}
	if total == 0 {
		return domain.NewPage([]domain.User{}, p, 0), nil
	}

	var rows []model.User
	err := r.db.WithContext(ctx).
		Preload("Roles").
		Order("created_at DESC").
		Limit(p.Limit()).
		Offset(p.Offset()).
		Find(&rows).Error
	if err != nil {
		return zero, translate(err)
	}

	items := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.ToDomain())
	}
	return domain.NewPage(items, p, total), nil
}

// TouchLastLogin records a successful sign-in.
//
// UpdateColumn, so the database-side trigger carries updated_at forward: signing
// in is not a change to the account, and letting it bump updated_at would make
// the column useless for spotting real edits.
func (r *UserRepo) TouchLastLogin(ctx context.Context, id uuid.UUID, at time.Time) error {
	res := r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", id).
		UpdateColumn("last_login_at", at)

	if res.Error != nil {
		return translate(res.Error)
	}
	return nil
}

// SetRoles replaces a user's roles atomically.
func (r *UserRepo) SetRoles(ctx context.Context, userID uuid.UUID, roleIDs []uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`DELETE FROM user_roles WHERE user_id = ?`, userID).Error; err != nil {
			return translate(err)
		}

		seen := make(map[uuid.UUID]struct{}, len(roleIDs))
		for _, roleID := range roleIDs {
			// The join table's primary key is (user_id, role_id), so a repeated
			// ID would abort the whole insert.
			if _, dup := seen[roleID]; dup {
				continue
			}
			seen[roleID] = struct{}{}

			if err := tx.Exec(
				`INSERT INTO user_roles (user_id, role_id) VALUES (?, ?)`,
				userID, roleID,
			).Error; err != nil {
				return translate(err)
			}
		}
		return nil
	})
}

// Roles returns every defined role.
func (r *UserRepo) Roles(ctx context.Context) ([]domain.Role, error) {
	var rows []model.Role
	if err := r.db.WithContext(ctx).Order("name ASC").Find(&rows).Error; err != nil {
		return nil, translate(err)
	}
	out := make([]domain.Role, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// RoleByName loads one role.
func (r *UserRepo) RoleByName(ctx context.Context, name string) (*domain.Role, error) {
	var row model.Role
	if err := r.db.WithContext(ctx).First(&row, "name = ?", name).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// CountAdmins returns how many active admins exist.
//
// Guards against removing the last one and locking everybody out of the panel —
// a state with no recovery path short of a database console.
func (r *UserRepo) CountAdmins(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).
		Raw(`
			SELECT count(DISTINCT u.id)
			FROM users u
			JOIN user_roles ur ON ur.user_id = u.id
			JOIN roles r ON r.id = ur.role_id
			WHERE u.deleted_at IS NULL AND u.is_active AND r.name = ?
		`, domain.RoleAdmin).
		Scan(&n).Error
	if err != nil {
		return 0, translate(err)
	}
	return n, nil
}

// UpsertByEmail inserts or updates a user by address.
//
// Not on the port — the seed uses it to create the first admin, which is what
// makes `make seed` able to bootstrap a usable panel. Application code goes
// through Create so that "does this account exist?" stays an explicit decision.
//
// password_hash is in the assignment list here, and only here: the seed's whole
// job is to establish credentials.
func (r *UserRepo) UpsertByEmail(ctx context.Context, u *domain.User) error {
	if u.ID == uuid.Nil {
		u.ID = domain.NewID()
	}
	row := model.UserFromDomain(*u)

	err := r.db.WithContext(ctx).
		Omit(clause.Associations).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "email"}},
			// The uniqueness constraint is a PARTIAL index; Postgres will not
			// infer one from a bare ON CONFLICT (email).
			TargetWhere: clause.Where{
				Exprs: []clause.Expression{clause.Expr{SQL: "deleted_at IS NULL"}},
			},
			DoUpdates: clause.AssignmentColumns([]string{
				"name", "avatar_url", "password_hash", "is_active",
			}),
		}).
		Create(&row).Error
	if err != nil {
		return translate(err)
	}

	// Read the surviving row's ID back: on a conflict the pre-existing row wins,
	// and the caller needs its real ID to attach roles to the right account.
	var existing model.User
	if err := r.db.WithContext(ctx).
		Select("id").
		First(&existing, "email = ?", u.Email).Error; err != nil {
		return translate(err)
	}
	u.ID = existing.ID
	return nil
}
