package middleware

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	platformauth "github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/auth"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/auth"
)

/*
Authentication and authorisation middleware.

Two separate middlewares, and the separation matters: RequireAuth answers "who is
this?" and RequirePermission answers "may they?". Collapsing them into one
`RequireAdmin` is what produces endpoints that check a role when they meant to
check a capability, and then quietly grant access when the role set changes.
*/

// principalContextKey is the key the authenticated principal is stored under.
//
// A private named type, not a string. A bare string key can collide with any
// other package's key of the same name, and the collision is silent — one
// middleware overwrites another's value and the wrong user is authorised.
type principalContextKey struct{}

// AuthService is what this package needs from the auth use case.
//
// One method. The middleware authenticates; it must not be able to sign anybody
// in, sign them out, or revoke a session, and a narrow interface is what makes
// that a compile-time fact rather than a convention.
type AuthService interface {
	Authenticate(ctx context.Context, token string) (*auth.Principal, error)
}

// RequireAuth rejects a request without a valid access token.
func RequireAuth(svc AuthService, log *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		token := bearerToken(c)
		if token == "" {
			return response.Fail(c, domain.ErrUnauthorized)
		}

		principal, err := svc.Authenticate(c.Context(), token)
		if err != nil {
			switch {
			case errors.Is(err, platformauth.ErrTokenExpired):
				// Distinguished from "invalid" so the client knows to refresh
				// rather than to bounce the user to the sign-in screen.
				return response.Fail(c, domain.ErrTokenExpired)
			case errors.Is(err, platformauth.ErrTokenInvalid):
				return response.Fail(c, domain.ErrUnauthorized)
			default:
				// A real failure — the database is down, say. 500, not 401:
				// telling a legitimate administrator their credentials are wrong
				// when the database is unreachable sends them to reset a password
				// that was never the problem.
				log.Error("authentication failed unexpectedly",
					slog.String("error", err.Error()))
				return response.Fail(c, err)
			}
		}

		c.Locals(principalContextKey{}, principal)
		return c.Next()
	}
}

// RequirePermission rejects a request whose user lacks a permission.
//
// Runs AFTER RequireAuth and depends on it having populated the context. A route
// that mounts this without RequireAuth in front gets no user and refuses
// everybody, which is the correct direction for that mistake to fall.
func RequirePermission(permission string) fiber.Handler {
	return func(c fiber.Ctx) error {
		user := UserFrom(c)
		if user == nil {
			return response.Fail(c, domain.ErrUnauthorized)
		}
		if !user.Can(permission) {
			// 403, not 404. The caller is authenticated, so hiding the existence
			// of the endpoint from them buys nothing — and a 404 here would make
			// a permissions bug look like a routing bug.
			return response.Fail(c, domain.ErrForbidden)
		}
		return c.Next()
	}
}

// RequireRole rejects a request whose user lacks a role.
//
// Prefer RequirePermission. This exists for the handful of checks that really are
// about identity rather than capability — "only an admin may manage roles" — and
// using it where a permission would do is how a role becomes load-bearing.
func RequireRole(role string) fiber.Handler {
	return func(c fiber.Ctx) error {
		user := UserFrom(c)
		if user == nil {
			return response.Fail(c, domain.ErrUnauthorized)
		}
		if !user.HasRole(role) {
			return response.Fail(c, domain.ErrForbidden)
		}
		return c.Next()
	}
}

// PrincipalFrom returns the authenticated principal, or nil.
//
// Every handler behind RequireAuth can assume this is non-nil. It returns a
// pointer rather than (principal, ok) so a handler that forgets to check gets a
// nil dereference in development rather than a zero-valued user with no roles
// that silently fails every permission check in production.
func PrincipalFrom(c fiber.Ctx) *auth.Principal {
	principal, _ := c.Locals(principalContextKey{}).(*auth.Principal)
	return principal
}

// UserFrom returns the authenticated user, or nil.
//
// The common case by a wide margin — most handlers want an identity, not a token
// — so it stays the short call and PrincipalFrom is reached for only by the two
// endpoints that need the token's own claims.
func UserFrom(c fiber.Ctx) *domain.User {
	principal := PrincipalFrom(c)
	if principal == nil {
		return nil
	}
	return &principal.User
}

// bearerToken extracts the token from the Authorization header.
//
// The header, not a cookie. The access token is held in memory by the client and
// sent explicitly; putting it in a cookie would make every request carry it
// automatically, which is what makes CSRF possible in the first place. The
// refresh token IS a cookie — but it is only ever presented to one endpoint, and
// that endpoint changes no state a CSRF attacker benefits from.
func bearerToken(c fiber.Ctx) string {
	header := c.Get(fiber.HeaderAuthorization)
	if header == "" {
		return ""
	}
	// Case-insensitive: RFC 7235 defines the scheme as case-insensitive, and
	// clients send "bearer" often enough that rejecting it is a support ticket.
	const prefix = "bearer "
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}
