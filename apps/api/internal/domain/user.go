package domain

import (
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Role names. Stored in a lookup table, not an enum, because an admin can create
// new roles at runtime — but these three are seeded and referenced in code, so
// they get constants.
const (
	RoleAdmin  = "admin"
	RoleEditor = "editor"
	RoleViewer = "viewer"
)

// Role is a named permission set.
type Role struct {
	ID          uuid.UUID
	Name        string
	Description string
	Permissions []string
	Timestamps
}

// HasPermission reports whether the role grants perm. "*" is a wildcard held only
// by admin.
func (r Role) HasPermission(perm string) bool {
	for _, p := range r.Permissions {
		if p == "*" || p == perm {
			return true
		}
	}
	return false
}

// User is an authenticated account. This platform has a handful of accounts, not
// a public signup flow — the model is shaped for an admin CMS.
type User struct {
	ID        uuid.UUID
	Email     string
	Name      string
	AvatarURL string

	// PasswordHash is empty for OAuth-only accounts. Nothing in the codebase
	// may serialise this field; the DTO layer has no path for it.
	PasswordHash string

	// OAuth identities. Nil when the account is password-only.
	GitHubID *string
	GoogleID *string

	Roles       []Role
	IsActive    bool
	LastLoginAt *time.Time

	Timestamps
	SoftDelete
}

// HasRole reports whether the user holds the named role.
func (u User) HasRole(name string) bool {
	for _, r := range u.Roles {
		if r.Name == name {
			return true
		}
	}
	return false
}

// IsAdmin is a convenience for the most common check.
func (u User) IsAdmin() bool { return u.HasRole(RoleAdmin) }

// Can reports whether any of the user's roles grants perm.
func (u User) Can(perm string) bool {
	for _, r := range u.Roles {
		if r.HasPermission(perm) {
			return true
		}
	}
	return false
}

// CanAuthenticate reports whether this account may log in at all. Checked after a
// correct password, so a deactivated or soft-deleted account cannot get a token
// even with valid credentials.
func (u User) CanAuthenticate() bool {
	return u.IsActive && !u.IsDeleted()
}

// RoleNames returns the user's role names, for embedding in a JWT claim.
func (u User) RoleNames() []string {
	names := make([]string, 0, len(u.Roles))
	for _, r := range u.Roles {
		names = append(names, r.Name)
	}
	return names
}

// NormaliseEmail lowercases and trims an address so lookups are stable. The
// column is citext, so this is belt-and-braces — but it also keeps the value
// consistent in logs and emails.
func NormaliseEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidateEmail checks an address is parseable. Deliberately permissive: the only
// way to truly validate an address is to send to it, and over-strict regexes
// reject valid addresses far more often than they catch typos.
func ValidateEmail(email string) error {
	addr := NormaliseEmail(email)
	if addr == "" {
		return NewValidationError(FieldError{Field: "email", Message: "is required"})
	}
	if _, err := mail.ParseAddress(addr); err != nil {
		return NewValidationError(FieldError{Field: "email", Message: "must be a valid email address"})
	}
	return nil
}

// Session is one issued refresh-token lineage — effectively one logged-in device.
//
// Sessions are hard-deleted, never soft-deleted: a revoked session must actually
// stop working, and a row that still exists is a row some query will eventually
// forget to filter.
type Session struct {
	ID     uuid.UUID
	UserID uuid.UUID

	// TokenHash is a SHA-256 of the refresh token. The raw token is never
	// stored, so a database leak does not hand over live sessions.
	TokenHash string

	// FamilyID groups every token in one rotation lineage. Reuse detection
	// revokes by family: if a consumed token reappears it has leaked, and
	// killing only that token would leave the attacker's rotated copy alive.
	FamilyID uuid.UUID

	UserAgent string
	IP        string

	ExpiresAt time.Time
	RevokedAt *time.Time

	// UsedAt marks the token as consumed by a refresh. A second presentation
	// of a used token is the reuse signal.
	UsedAt *time.Time

	Timestamps
}

// IsUsable reports whether this session may still mint an access token.
func (s Session) IsUsable(now time.Time) bool {
	return s.RevokedAt == nil && s.UsedAt == nil && now.Before(s.ExpiresAt)
}

// IsReuse reports whether presenting this session is a token-reuse event: the
// token was already consumed, but has not expired and was not revoked.
//
// An expired token being presented again is just a stale client, not an attack —
// treating it as compromise would log people out for closing a laptop lid.
func (s Session) IsReuse(now time.Time) bool {
	return s.UsedAt != nil && s.RevokedAt == nil && now.Before(s.ExpiresAt)
}
