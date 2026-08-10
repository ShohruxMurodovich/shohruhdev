// Package auth holds the authentication use cases: sign in, refresh, sign out.
package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/auth"
)

// Service handles authentication.
type Service struct {
	users    domain.UserRepository
	sessions domain.SessionRepository
	denylist domain.Denylist
	issuer   *auth.Issuer
	clock    domain.Clock
	log      *slog.Logger

	refreshTTL time.Duration
}

// Config is the service's configuration.
type Config struct {
	RefreshTTL time.Duration
}

// New constructs the service.
func New(
	users domain.UserRepository,
	sessions domain.SessionRepository,
	denylist domain.Denylist,
	issuer *auth.Issuer,
	clock domain.Clock,
	log *slog.Logger,
	cfg Config,
) *Service {
	return &Service{
		users:      users,
		sessions:   sessions,
		denylist:   denylist,
		issuer:     issuer,
		clock:      clock,
		log:        log,
		refreshTTL: cfg.RefreshTTL,
	}
}

// Tokens is what a successful sign-in or refresh produces.
type Tokens struct {
	AccessToken  string
	AccessExpiry time.Time
	// RefreshToken is the RAW token. It is returned to the caller once, to be
	// set as an HttpOnly cookie, and never stored or logged.
	RefreshToken  string
	RefreshExpiry time.Time
	User          domain.User
}

// Credentials is a sign-in attempt.
type Credentials struct {
	Email    string
	Password string
	// From the transport layer, never the body.
	UserAgent string
	IP        string
}

/*
ErrInvalidCredentials is returned for EVERY failed sign-in.

── ONE ERROR, DELIBERATELY ──

Not "no such user" and "wrong password". The distinction is exactly the
information an attacker wants: it turns the login endpoint into a free
account-enumeration oracle, and enumerated addresses are what make credential
stuffing efficient.

The same reasoning applies to a deactivated account. Telling someone their
account exists but is disabled confirms the address; the operator who disabled it
already knows, and the person affected needs to contact them anyway.
*/
var ErrInvalidCredentials = errors.New("invalid email or password")

// SignIn authenticates a user and issues tokens.
func (s *Service) SignIn(ctx context.Context, in Credentials) (*Tokens, error) {
	email := strings.TrimSpace(strings.ToLower(in.Email))
	if email == "" || in.Password == "" {
		// Still burns a hash, so an empty submission costs what a real one does.
		auth.VerifyDummy(in.Password)
		return nil, ErrInvalidCredentials
	}

	user, err := s.users.ByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			/*
			 THE TIMING EQUALISER.

			 Without this, an unknown address returns in microseconds while a
			 known one takes ~250 ms of bcrypt. That difference is measurable over
			 a handful of requests, and it hands over the account list.
			*/
			auth.VerifyDummy(in.Password)
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if err := auth.Verify(user.PasswordHash, in.Password); err != nil {
		if errors.Is(err, auth.ErrMismatch) {
			s.log.Info("failed sign-in",
				slog.String("email", email),
				slog.String("reason", "bad password"))
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	// Checked AFTER the password, so a disabled account is indistinguishable from
	// a wrong password to anyone who does not already know the password.
	if !user.IsActive || user.IsDeleted() {
		s.log.Warn("sign-in refused for an inactive account",
			slog.String("user_id", user.ID.String()))
		return nil, ErrInvalidCredentials
	}

	/*
	 Opportunistic rehash.

	 A successful sign-in is the only moment the plaintext exists, so it is the
	 only moment a hash created at a lower cost can be upgraded. A system that
	 skips this keeps every pre-existing account at whatever cost it was made
	 with, forever — and raising the constant then protects only new accounts.
	*/
	if auth.NeedsRehash(user.PasswordHash) {
		if hash, err := auth.Hash(in.Password); err == nil {
			if err := s.users.SetPassword(ctx, user.ID, hash); err != nil {
				// Not fatal: the sign-in succeeded and the old hash still works.
				s.log.Warn("could not upgrade a password hash",
					slog.String("user_id", user.ID.String()),
					slog.String("error", err.Error()))
			}
		}
	}

	if err := s.users.TouchLastLogin(ctx, user.ID, s.clock.Now()); err != nil {
		// A sign-in must not fail because a timestamp could not be written.
		s.log.Warn("could not record last_login_at",
			slog.String("user_id", user.ID.String()),
			slog.String("error", err.Error()))
	}

	// A NEW family: this is a fresh login, not a rotation of an existing one.
	return s.issue(ctx, *user, domain.NewID(), in.UserAgent, in.IP)
}

// ErrRefreshRejected is returned when a refresh token cannot be honoured.
var ErrRefreshRejected = errors.New("refresh token is invalid or expired")

// Refresh rotates a refresh token, issuing a new pair.
func (s *Service) Refresh(ctx context.Context, rawToken, userAgent, ip string) (*Tokens, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, ErrRefreshRejected
	}

	hash := auth.HashRefreshToken(rawToken)

	session, err := s.sessions.ByTokenHash(ctx, hash)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			// No such token. Either it never existed, or it was swept — both are
			// "sign in again".
			return nil, ErrRefreshRejected
		}
		return nil, err
	}

	now := s.clock.Now()

	/*
	 ── REUSE DETECTION ──

	 A token that has already been consumed is being presented a second time.
	 There are two ways that happens and no way to tell them apart:

	   1. The token leaked and an attacker is using it.
	   2. The legitimate client raced itself or replayed a response.

	 Since they are indistinguishable, the only safe response is to assume the
	 first. Revoking ONLY this token would leave the attacker's already-rotated
	 copy working — which is exactly the case rotation exists to catch — so the
	 whole FAMILY goes, and both parties must sign in again.
	*/
	if session.UsedAt != nil {
		s.log.Warn("refresh token reuse detected; revoking the session family",
			slog.String("user_id", session.UserID.String()),
			slog.String("family_id", session.FamilyID.String()),
			slog.String("ip", ip))

		if err := s.sessions.RevokeFamily(ctx, session.FamilyID, now); err != nil {
			s.log.Error("could not revoke the session family after reuse detection",
				slog.String("family_id", session.FamilyID.String()),
				slog.String("error", err.Error()))
		}
		return nil, ErrRefreshRejected
	}

	if !session.IsUsable(now) {
		return nil, ErrRefreshRejected
	}

	/*
	 Consume the token, and let the database decide the winner.

	 MarkUsed is a compare-and-set on `used_at IS NULL`. Two concurrent refreshes
	 both read a usable session; exactly one UPDATE affects a row. The loser gets
	 ErrNotFound here and is rejected — which is correct, because the winner's new
	 token is the only valid one.
	*/
	if err := s.sessions.MarkUsed(ctx, session.ID, now); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, ErrRefreshRejected
		}
		return nil, err
	}

	user, err := s.users.ByID(ctx, session.UserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, ErrRefreshRejected
		}
		return nil, err
	}

	// Re-checked on every refresh, not only at sign-in. Deactivating an account
	// has to end its access within one access-token lifetime, and this is the
	// only place that check can happen for a session already in flight.
	if !user.IsActive || user.IsDeleted() {
		if err := s.sessions.RevokeFamily(ctx, session.FamilyID, now); err != nil {
			s.log.Error("could not revoke sessions for a deactivated user",
				slog.String("user_id", user.ID.String()),
				slog.String("error", err.Error()))
		}
		return nil, ErrRefreshRejected
	}

	// The SAME family — this is a rotation, so reuse detection can still trace
	// the lineage back to the original sign-in.
	return s.issue(ctx, *user, session.FamilyID, userAgent, ip)
}

// SignOut revokes the presented refresh token and denylists the access token.
func (s *Service) SignOut(ctx context.Context, rawRefresh, accessJTI string, accessExpiry time.Time) error {
	now := s.clock.Now()

	if strings.TrimSpace(rawRefresh) != "" {
		session, err := s.sessions.ByTokenHash(ctx, auth.HashRefreshToken(rawRefresh))
		switch {
		case err == nil:
			// The whole FAMILY, not just this token. Signing out on a device
			// should not leave a rotated descendant alive.
			if err := s.sessions.RevokeFamily(ctx, session.FamilyID, now); err != nil {
				return err
			}
		case errors.Is(err, domain.ErrNotFound):
			// Already gone. Sign-out is idempotent by design: a client retrying
			// after a network failure must not get an error.
		default:
			return err
		}
	}

	s.DenyToken(ctx, accessJTI, accessExpiry)
	return nil
}

/*
DenyToken revokes one access token for whatever life it has left.

This is what closes the gap the stateless access token opens. Without it, a
signed-out token keeps working until it expires — up to fifteen minutes of access
after the user pressed the button, which is not what anyone means by signing out.

The TTL is exactly the remaining lifetime, so Redis reclaims the entry the moment
the token would have expired anyway. A denylist that grew without bound would be
a memory leak proportional to sign-outs.

Returns nothing on purpose. Every caller has already revoked the refresh token by
this point, so the session cannot be extended either way, and failing a sign-out
because Redis was briefly unreachable would leave the user holding credentials
they explicitly asked to be rid of. The failure is logged at ERROR instead.
*/
func (s *Service) DenyToken(ctx context.Context, jti string, expiry time.Time) {
	if jti == "" || s.denylist == nil {
		return
	}
	remaining := expiry.Sub(s.clock.Now())
	if remaining <= 0 {
		// Already expired; the signature check alone will reject it.
		return
	}
	if err := s.denylist.Add(ctx, jti, remaining); err != nil {
		s.log.Error("could not denylist a revoked access token",
			slog.String("jti", jti),
			slog.String("error", err.Error()))
	}
}

// SignOutEverywhere revokes every session a user holds.
func (s *Service) SignOutEverywhere(ctx context.Context, userID uuid.UUID) error {
	return s.sessions.RevokeAllForUser(ctx, userID, s.clock.Now())
}

// Principal is who a verified access token identifies.
//
// It carries the identifying claims alongside the user, so a handler that needs
// the JTI (to denylist it) or the session ID (to mark "this device") gets them
// from the request context instead of verifying the same token a second time.
type Principal struct {
	User domain.User
	// TokenID is the JTI — the unit of revocation for the access token.
	TokenID string
	// SessionID is the refresh session this token was minted alongside.
	SessionID uuid.UUID
	// ExpiresAt bounds how long a denylist entry for this token needs to live.
	ExpiresAt time.Time
}

// Authenticate verifies an access token and returns the principal behind it.
//
// Called on every authenticated request, so the order matters: the signature
// check is free and rejects almost everything, the denylist is one Redis GET, and
// only then does it touch Postgres.
func (s *Service) Authenticate(ctx context.Context, token string) (*Principal, error) {
	claims, err := s.issuer.Verify(token)
	if err != nil {
		return nil, err
	}

	if s.denylist != nil {
		revoked, err := s.denylist.Contains(ctx, claims.ID)
		if err != nil {
			/*
			 FAILING OPEN, deliberately, and this is the one place it is arguable.

			 A Redis outage would otherwise lock every administrator out of the
			 panel — including the person trying to fix Redis. The token is still
			 cryptographically valid and short-lived, and the denylist only covers
			 the minutes between an explicit sign-out and natural expiry.

			 Logged at ERROR because it is a real degradation, not a shrug.
			*/
			s.log.Error("denylist unavailable; accepting a token that may have been revoked",
				slog.String("error", err.Error()))
		} else if revoked {
			return nil, auth.ErrTokenInvalid
		}
	}

	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, auth.ErrTokenInvalid
	}

	user, err := s.users.ByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, auth.ErrTokenInvalid
		}
		return nil, err
	}

	// Roles are read here, per request, rather than carried in the token — so
	// revoking a role takes effect immediately instead of at the end of the
	// token's life.
	if !user.IsActive || user.IsDeleted() {
		return nil, auth.ErrTokenInvalid
	}

	// Verify guarantees sid is present and this is the only place it is parsed,
	// so a malformed one is a forged or corrupted token rather than a bad state.
	sessionID, err := uuid.Parse(claims.SessionID)
	if err != nil {
		return nil, auth.ErrTokenInvalid
	}

	principal := &Principal{
		User:      *user,
		TokenID:   claims.ID,
		SessionID: sessionID,
	}
	if claims.ExpiresAt != nil {
		principal.ExpiresAt = claims.ExpiresAt.Time
	}
	return principal, nil
}

// Sessions lists a user's active devices.
func (s *Service) Sessions(ctx context.Context, userID uuid.UUID) ([]domain.Session, error) {
	return s.sessions.ActiveForUser(ctx, userID)
}

// RevokeSession ends one session, checking it belongs to the caller.
func (s *Service) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	// Matched against the CALLER's own active sessions rather than fetched by ID.
	// The port has no ByID — deliberately, since the only lookup key for a
	// session is its token hash — and scoping to the caller is also what stops
	// this endpoint revoking somebody else's session by guessing a UUID.
	active, err := s.sessions.ActiveForUser(ctx, userID)
	if err != nil {
		return err
	}
	for _, candidate := range active {
		if candidate.ID == sessionID {
			return s.sessions.Revoke(ctx, sessionID, s.clock.Now())
		}
	}
	// Not found among the CALLER's sessions. Reported as not-found rather than
	// forbidden, so the endpoint cannot be used to probe for other users' session
	// IDs.
	return domain.ErrNotFound
}

// SweepExpired deletes dead sessions. Called from a periodic job.
func (s *Service) SweepExpired(ctx context.Context) (int64, error) {
	return s.sessions.DeleteExpired(ctx, s.clock.Now())
}

// issue mints a token pair and records the session.
func (s *Service) issue(ctx context.Context, user domain.User, familyID uuid.UUID, userAgent, ip string) (*Tokens, error) {
	/*
	 The session ID is generated HERE, before either token exists, because both
	 need it: the access token carries it as `sid`, and the row is created with
	 it. Letting the database assign it would mean minting the access token after
	 the insert — an extra round trip on the hottest path in the auth flow, to
	 learn a value we can generate correctly ourselves.
	*/
	sessionID := domain.NewID()

	access, err := s.issuer.Issue(user.ID, sessionID)
	if err != nil {
		return nil, err
	}

	rawRefresh, refreshHash, err := auth.NewRefreshToken()
	if err != nil {
		return nil, err
	}

	now := s.clock.Now()
	expires := now.Add(s.refreshTTL)

	session := domain.Session{
		ID:        sessionID,
		UserID:    user.ID,
		TokenHash: refreshHash,
		FamilyID:  familyID,
		UserAgent: truncate(userAgent, 500),
		IP:        ip,
		ExpiresAt: expires,
	}
	if err := s.sessions.Create(ctx, &session); err != nil {
		// The access token was already minted and references a session that does
		// not exist. It is discarded with this error and never reaches a client,
		// so the dangling reference dies here.
		return nil, fmt.Errorf("auth: record session: %w", err)
	}

	// The hash is never logged, and neither is the raw token. A log line
	// containing either is a credential in a file with different access controls
	// from the database.
	return &Tokens{
		AccessToken:   access.Token,
		AccessExpiry:  access.ExpiresAt,
		RefreshToken:  rawRefresh,
		RefreshExpiry: expires,
		User:          user,
	}, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
