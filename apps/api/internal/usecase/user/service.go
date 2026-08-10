// Package user holds the admin use cases for account management.
//
// Separate from usecase/auth on purpose. Auth answers "is this person who they
// say they are?" for an anonymous caller; this package answers "may this
// administrator change that account?" for an authenticated one. They share a
// repository and nothing else, and merging them would put account creation one
// typo away from the sign-in path.
package user

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/auth"
)

// Service is the user-management use case.
type Service struct {
	users    domain.UserRepository
	sessions domain.SessionRepository
	clock    domain.Clock
	log      *slog.Logger
}

// New constructs the service.
func New(users domain.UserRepository, sessions domain.SessionRepository, clock domain.Clock, log *slog.Logger) *Service {
	return &Service{users: users, sessions: sessions, clock: clock, log: log}
}

/*
ErrLastAdmin is returned when an operation would leave nobody able to administer
the site.

Wraps domain.ErrConflict so the transport layer maps it to 409 rather than 500.
That mapping is the whole reason for the wrap: a bare sentinel here reaches
response.Fail as an unrecognised error and the administrator is told "an
unexpected error occurred" — which is both wrong and unhelpful, because nothing
unexpected happened and the message hides the one thing they need to know.

409 is the right code: the request is well-formed and the caller is authorised.
It conflicts with the current state of the system, and the remedy is to change
that state — promote somebody else first.
*/
var ErrLastAdmin = domain.WithPublicMessage(
	fmt.Errorf("%w: last active administrator", domain.ErrConflict),
	"This is the last active administrator. Grant the admin role to another "+
		"account before removing it from this one, or nobody will be able to "+
		"administer the site.")

// List returns a page of accounts.
func (s *Service) List(ctx context.Context, page, perPage int) (domain.Page[domain.User], error) {
	return s.users.List(ctx, domain.NewPageRequest(page, perPage))
}

// ByID loads one account.
func (s *Service) ByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return s.users.ByID(ctx, id)
}

// Roles lists the assignable roles.
func (s *Service) Roles(ctx context.Context) ([]domain.Role, error) {
	return s.users.Roles(ctx)
}

// CreateInput is a new account.
type CreateInput struct {
	Email     string
	Name      string
	Password  string
	AvatarURL string
	RoleIDs   []uuid.UUID
	IsActive  bool
}

// Create adds an account.
func (s *Service) Create(ctx context.Context, in CreateInput) (*domain.User, error) {
	var fields []domain.FieldError

	email := normaliseEmail(in.Email)
	if email == "" {
		fields = append(fields, domain.FieldError{Field: "email", Message: "is required"})
	} else if !looksLikeEmail(email) {
		fields = append(fields, domain.FieldError{Field: "email", Message: "is not a valid address"})
	}
	if strings.TrimSpace(in.Name) == "" {
		fields = append(fields, domain.FieldError{Field: "name", Message: "is required"})
	}
	if err := auth.Validate(in.Password); err != nil {
		fields = append(fields, domain.FieldError{Field: "password", Message: err.Error()})
	}
	if len(in.RoleIDs) == 0 {
		// An account with no role can sign in and see nothing. That is not a
		// useful state, and it looks like a broken panel rather than a
		// permissions decision.
		fields = append(fields, domain.FieldError{
			Field: "role_ids", Message: "at least one role is required",
		})
	}
	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	hash, err := auth.Hash(in.Password)
	if err != nil {
		return nil, err
	}

	user := &domain.User{
		ID:           domain.NewID(),
		Email:        email,
		Name:         strings.TrimSpace(in.Name),
		AvatarURL:    strings.TrimSpace(in.AvatarURL),
		PasswordHash: hash,
		IsActive:     in.IsActive,
	}
	if err := s.users.Create(ctx, user); err != nil {
		return nil, err
	}
	if err := s.users.SetRoles(ctx, user.ID, in.RoleIDs); err != nil {
		return nil, err
	}

	s.log.Info("user created",
		slog.String("id", user.ID.String()),
		slog.String("email", user.Email),
		slog.Int("roles", len(in.RoleIDs)))

	return s.users.ByID(ctx, user.ID)
}

// UpdateInput is an account edit.
//
// No password field. Changing somebody's password is a separate, deliberate act
// with its own endpoint and its own audit line — folding it into a general update
// means every profile save is a potential credential change.
type UpdateInput struct {
	Name      string
	AvatarURL string
	IsActive  *bool
	RoleIDs   []uuid.UUID
}

// Update edits an account.
func (s *Service) Update(ctx context.Context, actorID, id uuid.UUID, in UpdateInput) (*domain.User, error) {
	user, err := s.users.ByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(in.Name) != "" {
		user.Name = strings.TrimSpace(in.Name)
	}
	user.AvatarURL = strings.TrimSpace(in.AvatarURL)

	deactivating := in.IsActive != nil && !*in.IsActive && user.IsActive
	losingAdmin := in.RoleIDs != nil && user.IsAdmin() && !containsAdminRole(ctx, s, in.RoleIDs)

	/*
	 ── THE LOCKOUT GUARD ──

	 Deactivating the last administrator, or taking the admin role off them,
	 leaves a site nobody can administer. There is no recovery path short of a
	 database console, and the person who would need it is the one who just
	 locked themselves out.

	 Checked for BOTH paths, because they reach the same end state by different
	 routes and guarding only the obvious one is how the other becomes the bug.
	*/
	if deactivating || losingAdmin {
		if err := s.assertNotLastAdmin(ctx, id); err != nil {
			return nil, err
		}
	}

	// A separate, blunter rule: you may not deactivate yourself. Even with other
	// administrators present, it ends the current session mid-action and looks
	// exactly like a crash.
	if deactivating && actorID == id {
		return nil, domain.NewValidationError(domain.FieldError{
			Field:   "is_active",
			Message: "you cannot deactivate your own account",
		})
	}

	if in.IsActive != nil {
		user.IsActive = *in.IsActive
	}

	if err := s.users.Update(ctx, user); err != nil {
		return nil, err
	}
	if in.RoleIDs != nil {
		if err := s.users.SetRoles(ctx, id, in.RoleIDs); err != nil {
			return nil, err
		}
	}

	// Deactivation must end the account's sessions. Leaving them alive means a
	// disabled user keeps working until their refresh token expires — up to
	// thirty days of access after somebody pressed "deactivate".
	if in.IsActive != nil && !*in.IsActive {
		if err := s.sessions.RevokeAllForUser(ctx, id, s.clock.Now()); err != nil {
			s.log.Error("could not revoke sessions for a deactivated user",
				slog.String("user_id", id.String()),
				slog.String("error", err.Error()))
		}
	}

	s.log.Info("user updated",
		slog.String("id", id.String()),
		slog.String("by", actorID.String()))

	return s.users.ByID(ctx, id)
}

// SetPassword changes an account's password.
func (s *Service) SetPassword(ctx context.Context, actorID, id uuid.UUID, password string) error {
	if err := auth.Validate(password); err != nil {
		return domain.NewValidationError(domain.FieldError{
			Field: "password", Message: err.Error(),
		})
	}

	hash, err := auth.Hash(password)
	if err != nil {
		return err
	}
	if err := s.users.SetPassword(ctx, id, hash); err != nil {
		return err
	}

	/*
	 Every OTHER session for this account is revoked.

	 A password change is what somebody does when they believe their credentials
	 are compromised. Leaving the attacker's session alive is the one outcome
	 that makes the whole action pointless — so the sessions go, and the person
	 who changed it signs in again with the password they just chose.
	*/
	if err := s.sessions.RevokeAllForUser(ctx, id, s.clock.Now()); err != nil {
		s.log.Error("could not revoke sessions after a password change",
			slog.String("user_id", id.String()),
			slog.String("error", err.Error()))
	}

	s.log.Warn("password changed",
		slog.String("user_id", id.String()),
		slog.String("by", actorID.String()),
		slog.Bool("self", actorID == id))
	return nil
}

// Delete soft-deletes an account.
func (s *Service) Delete(ctx context.Context, actorID, id uuid.UUID) error {
	if actorID == id {
		return domain.NewValidationError(domain.FieldError{
			Field: "id", Message: "you cannot delete your own account",
		})
	}
	if err := s.assertNotLastAdmin(ctx, id); err != nil {
		return err
	}

	if err := s.users.SoftDelete(ctx, id); err != nil {
		return err
	}
	if err := s.sessions.RevokeAllForUser(ctx, id, s.clock.Now()); err != nil {
		s.log.Error("could not revoke sessions for a deleted user",
			slog.String("user_id", id.String()),
			slog.String("error", err.Error()))
	}

	s.log.Warn("user deleted",
		slog.String("id", id.String()), slog.String("by", actorID.String()))
	return nil
}

// assertNotLastAdmin refuses an operation that would remove the final
// administrator.
//
// CountAdmins counts ACTIVE, non-deleted users holding the admin role. The target
// is only interesting if they are one of them: removing a non-admin, or an
// already-inactive one, cannot change the count.
func (s *Service) assertNotLastAdmin(ctx context.Context, id uuid.UUID) error {
	target, err := s.users.ByID(ctx, id)
	if err != nil {
		return err
	}
	if !target.IsAdmin() || !target.IsActive {
		return nil
	}

	count, err := s.users.CountAdmins(ctx)
	if err != nil {
		return err
	}
	if count <= 1 {
		return ErrLastAdmin
	}
	return nil
}

// containsAdminRole reports whether a role-ID set includes the admin role.
func containsAdminRole(ctx context.Context, s *Service, ids []uuid.UUID) bool {
	adminRole, err := s.users.RoleByName(ctx, domain.RoleAdmin)
	if err != nil {
		// The role is seeded by a migration, so a lookup failure here means the
		// database is unreachable or unmigrated. Reporting "yes, admin is in the
		// set" is the SAFE answer: it makes the lockout guard decline to run,
		// which fails the operation rather than permitting the one change that
		// cannot be undone.
		s.log.Error("could not resolve the admin role while checking a role change",
			slog.String("error", err.Error()))
		return true
	}
	for _, id := range ids {
		if id == adminRole.ID {
			return true
		}
	}
	return false
}

func normaliseEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

/*
looksLikeEmail is a shape check, not RFC 5322 validation.

Full RFC 5322 is famously permissive — quoted strings, comments, IP-literal
domains — and implementing it exactly would ACCEPT more addresses than any mail
server here would deliver to. The only real test of an address is sending to it;
this catches the mistake worth catching at the boundary, which is a missing @ or
a truncated paste.
*/
func looksLikeEmail(email string) bool {
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 {
		return false
	}
	domainPart := email[at+1:]
	if !strings.Contains(domainPart, ".") || strings.HasPrefix(domainPart, ".") || strings.HasSuffix(domainPart, ".") {
		return false
	}
	return !strings.ContainsAny(email, " \t\r\n")
}
