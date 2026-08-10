package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// ---------------------------------------------------------------------------
// roles
// ---------------------------------------------------------------------------

// Role is the roles row.
type Role struct {
	ID          uuid.UUID `gorm:"column:id;primaryKey"`
	Name        string    `gorm:"column:name"`
	Description string    `gorm:"column:description"`
	Permissions TextArray `gorm:"column:permissions;type:text[]"`
	Timestamps
}

func (Role) TableName() string { return "roles" }

// ToDomain converts the row to a domain entity.
func (r Role) ToDomain() domain.Role {
	return domain.Role{
		ID:          r.ID,
		Name:        r.Name,
		Description: r.Description,
		Permissions: []string(r.Permissions),
		Timestamps: domain.Timestamps{
			CreatedAt: r.CreatedAt,
			UpdatedAt: r.UpdatedAt,
		},
	}
}

// ---------------------------------------------------------------------------
// users
// ---------------------------------------------------------------------------

// User is the users row.
//
// PasswordHash is mapped, because the repository has to read it to verify a
// login. Nothing above this layer may carry it: domain.User holds it, and the DTO
// package has no field for it and no mapper that could produce one.
type User struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	Email     string    `gorm:"column:email"`
	Name      string    `gorm:"column:name"`
	AvatarURL string    `gorm:"column:avatar_url"`

	PasswordHash string `gorm:"column:password_hash"`

	GitHubID *string `gorm:"column:github_id"`
	GoogleID *string `gorm:"column:google_id"`

	// many2many through user_roles. The join table carries a granted_at that
	// nothing reads yet, which is why it is not modelled as its own struct.
	Roles []Role `gorm:"many2many:user_roles;joinForeignKey:user_id;joinReferences:role_id"`

	IsActive    bool       `gorm:"column:is_active"`
	LastLoginAt *time.Time `gorm:"column:last_login_at"`

	Timestamps
	SoftDelete
}

func (User) TableName() string { return "users" }

// ToDomain converts the row to a domain entity.
func (u User) ToDomain() domain.User {
	out := domain.User{
		ID:           u.ID,
		Email:        u.Email,
		Name:         u.Name,
		AvatarURL:    u.AvatarURL,
		PasswordHash: u.PasswordHash,
		GitHubID:     u.GitHubID,
		GoogleID:     u.GoogleID,
		IsActive:     u.IsActive,
		LastLoginAt:  u.LastLoginAt,
		Timestamps: domain.Timestamps{
			CreatedAt: u.CreatedAt,
			UpdatedAt: u.UpdatedAt,
		},
		SoftDelete: domain.SoftDelete{DeletedAt: timePtr(u.DeletedAt)},
	}
	for _, role := range u.Roles {
		out.Roles = append(out.Roles, role.ToDomain())
	}
	return out
}

// UserFromDomain converts a domain entity to a row.
//
// Roles are NOT copied: GORM would upsert them alongside the user, so saving a
// user loaded with roles preloaded would rewrite the role rows — including their
// permission arrays. Roles are assigned through SetRoles, which owns the join
// table.
func UserFromDomain(u domain.User) User {
	return User{
		ID:           u.ID,
		Email:        u.Email,
		Name:         u.Name,
		AvatarURL:    u.AvatarURL,
		PasswordHash: u.PasswordHash,
		GitHubID:     u.GitHubID,
		GoogleID:     u.GoogleID,
		IsActive:     u.IsActive,
		LastLoginAt:  u.LastLoginAt,
		SoftDelete:   SoftDelete{DeletedAt: deletedAt(u.DeletedAt)},
	}
}

// ---------------------------------------------------------------------------
// sessions
// ---------------------------------------------------------------------------

// Session is the sessions row.
//
// No SoftDelete, matching the schema. A revoked session must actually stop
// working, and a soft-deleted row is one some future query forgets to filter.
type Session struct {
	ID     uuid.UUID `gorm:"column:id;primaryKey"`
	UserID uuid.UUID `gorm:"column:user_id"`

	TokenHash string    `gorm:"column:token_hash"`
	FamilyID  uuid.UUID `gorm:"column:family_id"`

	UserAgent string `gorm:"column:user_agent"`
	// `inet` in Postgres. Mapped as a string and written as NULL when empty —
	// an empty string is not a valid inet and the insert would fail.
	IP *string `gorm:"column:ip;type:inet"`

	ExpiresAt time.Time  `gorm:"column:expires_at"`
	RevokedAt *time.Time `gorm:"column:revoked_at"`
	UsedAt    *time.Time `gorm:"column:used_at"`

	Timestamps
}

func (Session) TableName() string { return "sessions" }

// ToDomain converts the row to a domain entity.
func (s Session) ToDomain() domain.Session {
	ip := ""
	if s.IP != nil {
		ip = *s.IP
	}
	return domain.Session{
		ID:        s.ID,
		UserID:    s.UserID,
		TokenHash: s.TokenHash,
		FamilyID:  s.FamilyID,
		UserAgent: s.UserAgent,
		IP:        ip,
		ExpiresAt: s.ExpiresAt,
		RevokedAt: s.RevokedAt,
		UsedAt:    s.UsedAt,
		Timestamps: domain.Timestamps{
			CreatedAt: s.CreatedAt,
			UpdatedAt: s.UpdatedAt,
		},
	}
}

// SessionFromDomain converts a domain entity to a row.
func SessionFromDomain(s domain.Session) Session {
	var ip *string
	// An empty string is not a valid inet; Postgres rejects it outright. NULL is
	// the correct representation of "we did not record an address".
	if s.IP != "" {
		value := s.IP
		ip = &value
	}
	return Session{
		ID:        s.ID,
		UserID:    s.UserID,
		TokenHash: s.TokenHash,
		FamilyID:  s.FamilyID,
		UserAgent: s.UserAgent,
		IP:        ip,
		ExpiresAt: s.ExpiresAt,
		RevokedAt: s.RevokedAt,
		UsedAt:    s.UsedAt,
	}
}
