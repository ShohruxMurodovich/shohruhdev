package seed

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/auth"
)

/*
Bootstrap of the first administrator.

Separate from the content seed because it is the one seed that writes a secret,
and because its idempotence rule is the opposite of everything else in this
package. Content upserts overwrite: running `make seed` twice should leave the
site's copy matching the source data. A password must NOT work that way — an
operator who rotates the admin password and then re-runs the seeder to pick up a
new blog post would find their rotation silently undone.

So the rule here is: create fully, update conservatively. The password is written
only when this account is being created, or when the operator explicitly supplies
one in the environment. Everything else — role, active flag, display name — is
converged on every run, because those are configuration rather than secrets.
*/

// AdminResult reports what the bootstrap did, so the caller can print an
// accurate line rather than a hopeful one.
type AdminResult struct {
	Email string
	// Created is false when the account already existed.
	Created bool
	// PasswordSet reports whether a password was written this run.
	PasswordSet bool
	// GeneratedPassword is non-empty only when the seeder invented one. It is
	// returned rather than logged, because the caller writes to stdout and the
	// logger may be shipping JSON to Loki — a generated credential belongs on the
	// operator's terminal, not in a log aggregator with a 30-day retention.
	GeneratedPassword string
	// RoleAttached is false when the admin role was already present.
	RoleAttached bool
}

// SeedAdmin creates or converges the bootstrap administrator.
//
// Returns ErrAdminEmailMissing if no address is configured; every other failure
// is a real error. A configured address with no password is NOT an error — that
// is the generate-and-print path.
func (r *Runner) SeedAdmin(ctx context.Context, cfg config.Admin) (*AdminResult, error) {
	email := strings.TrimSpace(strings.ToLower(cfg.Email))
	if email == "" {
		return nil, ErrAdminEmailMissing
	}
	if r.users == nil {
		return nil, errors.New("seed: admin bootstrap requires a user repository")
	}

	res := &AdminResult{Email: email}

	existing, err := r.users.ByEmail(ctx, email)
	switch {
	case err == nil:
		// Account exists. Do not touch the password unless one was explicitly
		// supplied — see the file comment.
	case errors.Is(err, domain.ErrNotFound):
		existing = nil
		res.Created = true
	default:
		return nil, fmt.Errorf("look up admin: %w", err)
	}

	password := strings.TrimSpace(cfg.Password)
	if password == "" && res.Created {
		password, err = generatePassword()
		if err != nil {
			return nil, fmt.Errorf("generate admin password: %w", err)
		}
		res.GeneratedPassword = password
	}

	// The hash is computed before the write, so a password that fails validation
	// (too short, or past bcrypt's 72-byte truncation point) aborts before the
	// row exists rather than leaving an account nobody can sign into.
	var hash string
	if password != "" {
		hash, err = auth.Hash(password)
		if err != nil {
			return nil, fmt.Errorf("hash admin password (ADMIN_PASSWORD): %w", err)
		}
		res.PasswordSet = true
	}

	user := &domain.User{
		Email:    email,
		Name:     strings.TrimSpace(cfg.Name),
		IsActive: true,
	}
	if user.Name == "" {
		user.Name = "Administrator"
	}
	if existing != nil {
		user.ID = existing.ID
		user.AvatarURL = existing.AvatarURL
		// Carry the stored hash forward. UpsertByEmail always assigns
		// password_hash, so passing an empty string here would blank the
		// credential of an account that was working a moment ago.
		user.PasswordHash = existing.PasswordHash
	}
	if hash != "" {
		user.PasswordHash = hash
	}
	if user.PasswordHash == "" {
		// Only reachable for a pre-existing account whose hash is already empty —
		// an OAuth-only user, say. Writing it back unchanged is correct, but
		// saying so is better than leaving the operator to discover that sign-in
		// still fails.
		r.log.Warn("admin account has no password set; sign-in with an email and password will not work",
			slog.String("email", email),
			slog.String("hint", "set ADMIN_PASSWORD and re-run `make seed`"))
	}

	if err := r.users.UpsertByEmail(ctx, user); err != nil {
		return nil, fmt.Errorf("upsert admin: %w", err)
	}

	attached, err := r.attachAdminRole(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	res.RoleAttached = attached

	return res, nil
}

// ErrAdminEmailMissing reports that no bootstrap address is configured.
var ErrAdminEmailMissing = errors.New("seed: ADMIN_EMAIL is not set")

// attachAdminRole grants the admin role, preserving any roles already held.
//
// SetRoles replaces the whole set, so the current roles are read first. Grabbing
// the shortcut — SetRoles(id, []uuid.UUID{adminID}) — would silently strip every
// other role from an account that had them, which is the kind of thing nobody
// notices until a permission check fails months later.
func (r *Runner) attachAdminRole(ctx context.Context, userID uuid.UUID) (bool, error) {
	adminRole, err := r.users.RoleByName(ctx, domain.RoleAdmin)
	if err != nil {
		// The three built-in roles ship in the auth migration, so a missing admin
		// role means migrations have not run. Say that, rather than reporting a
		// bare "not found" against a table the operator has never heard of.
		if errors.Is(err, domain.ErrNotFound) {
			return false, fmt.Errorf(
				"role %q does not exist; run `make migrate` before seeding: %w",
				domain.RoleAdmin, err)
		}
		return false, fmt.Errorf("look up admin role: %w", err)
	}

	current, err := r.users.ByID(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("reload admin: %w", err)
	}

	ids := make([]uuid.UUID, 0, len(current.Roles)+1)
	for _, role := range current.Roles {
		if role.ID == adminRole.ID {
			return false, nil
		}
		ids = append(ids, role.ID)
	}
	ids = append(ids, adminRole.ID)

	if err := r.users.SetRoles(ctx, userID, ids); err != nil {
		return false, fmt.Errorf("grant admin role: %w", err)
	}
	return true, nil
}

/*
Generated-password alphabet.

Ambiguous glyphs are excluded — no O/0, no I/l/1 — because this password is
printed to a terminal and then retyped by a human at least once. A character set
that produces support tickets is not more secure for having produced them.

65 symbols at length 24 is log2(65)*24 ≈ 144 bits — far past anything
brute-force reachable, which leaves the length as the only thing worth
defending: it must clear auth.MinPasswordLen (12) and stay under bcrypt's
72-byte truncation point. Both are asserted in admin_test.go.
*/
const (
	passwordAlphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789-_=+.!@#"
	passwordLength   = 24
)

// generatePassword returns a cryptographically random password.
//
// crypto/rand, and rand.Int rather than modulo over a byte — taking a byte mod 68
// makes the first 60 symbols measurably likelier than the rest. The bias is small
// and it is also completely avoidable.
func generatePassword() (string, error) {
	limit := big.NewInt(int64(len(passwordAlphabet)))
	out := make([]byte, passwordLength)
	for i := range out {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		out[i] = passwordAlphabet[n.Int64()]
	}
	return string(out), nil
}
