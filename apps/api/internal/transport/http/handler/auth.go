package handler

import (
	"errors"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/middleware"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/auth"
)

/*
Authentication endpoints.

── WHERE EACH TOKEN LIVES, AND WHY ──

The ACCESS token is returned in the response body. The client holds it in memory
and sends it as `Authorization: Bearer`. It is deliberately NOT a cookie: a
cookie is attached automatically to every request, which is the precondition for
CSRF. Nor is it localStorage — anything reachable by JavaScript is reachable by
injected JavaScript, and an access token in localStorage survives a page reload
for an attacker exactly as conveniently as for the user.

Holding it in memory means a page refresh loses it. That is fine, and is what the
refresh endpoint is for.

The REFRESH token is an HttpOnly cookie. It cannot be read by JavaScript at all,
so an XSS that steals everything reachable from the page still cannot take the
long-lived credential. It is scoped to the refresh and sign-out paths, so it is
not sent with ordinary API calls — a cookie sent everywhere is a cookie in every
log and every proxy.
*/

// refreshCookieName is the cookie the refresh token lives in.
//
// The `__Host-` prefix is a browser-enforced guarantee, not a convention: a
// cookie with this prefix is REJECTED unless it is Secure, has no Domain
// attribute, and has Path=/. That means a subdomain — including one an attacker
// controls after a takeover — cannot set or overwrite it.
const refreshCookieName = "__Host-shdev_refresh"

// devRefreshCookieName is used when TLS is off.
//
// `__Host-` requires Secure, which browsers refuse to set over plain http. Local
// development runs on http, so the prefix is dropped there — and ONLY there,
// keyed off the same flag that sets Secure, so the two cannot drift apart.
const devRefreshCookieName = "shdev_refresh"

// Auth serves the authentication endpoints.
type Auth struct {
	svc          *auth.Service
	log          *slog.Logger
	cookieSecure bool
}

// NewAuth constructs the handler.
func NewAuth(svc *auth.Service, log *slog.Logger, cfg config.Auth) *Auth {
	return &Auth{svc: svc, log: log, cookieSecure: cfg.CookieSecure}
}

// SignIn authenticates and issues a token pair.
func (h *Auth) SignIn(c fiber.Ctx) error {
	var req dto.SignInRequest
	if err := c.Bind().Body(&req); err != nil {
		return response.Fail(c, domain.NewValidationError(domain.FieldError{
			Field: "body", Message: "must be valid JSON",
		}))
	}

	tokens, err := h.svc.SignIn(c.Context(), auth.Credentials{
		Email:    req.Email,
		Password: req.Password,
		// From the connection and headers, never the body.
		UserAgent: c.Get(fiber.HeaderUserAgent),
		IP:        middleware.ClientIP(c),
	})
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			// 401 with one generic message. See auth.ErrInvalidCredentials for
			// why there is no "no such user" variant.
			return response.Fail(c, domain.ErrUnauthorized)
		}
		return response.Fail(c, err)
	}

	h.setRefreshCookie(c, tokens.RefreshToken, tokens.RefreshExpiry)
	return response.OK(c, dto.SessionFrom(tokens))
}

// Refresh rotates the refresh token.
func (h *Auth) Refresh(c fiber.Ctx) error {
	// The cookie is the only accepted source. Accepting it from the body too
	// would let a page's JavaScript read a token it was never meant to see —
	// which is the entire reason it is HttpOnly.
	raw := c.Cookies(h.cookieName())
	if raw == "" {
		return response.Fail(c, domain.ErrUnauthorized)
	}

	tokens, err := h.svc.Refresh(
		c.Context(),
		raw,
		c.Get(fiber.HeaderUserAgent),
		middleware.ClientIP(c),
	)
	if err != nil {
		if errors.Is(err, auth.ErrRefreshRejected) {
			// The cookie is cleared on rejection. Leaving a dead token in the
			// browser means every subsequent page load retries it and fails,
			// which looks like a broken site rather than an expired session.
			h.clearRefreshCookie(c)
			return response.Fail(c, domain.ErrUnauthorized)
		}
		return response.Fail(c, err)
	}

	h.setRefreshCookie(c, tokens.RefreshToken, tokens.RefreshExpiry)
	return response.OK(c, dto.SessionFrom(tokens))
}

// SignOut revokes the session.
func (h *Auth) SignOut(c fiber.Ctx) error {
	// The access token's JTI, so it can be denylisted for its remaining life.
	// Without this a signed-out token keeps working until it expires — up to
	// fifteen minutes of access after the user pressed the button.
	var jti string
	var expiry time.Time
	if p := middleware.PrincipalFrom(c); p != nil {
		jti, expiry = p.TokenID, p.ExpiresAt
	}

	if err := h.svc.SignOut(c.Context(), c.Cookies(h.cookieName()), jti, expiry); err != nil {
		return response.Fail(c, err)
	}

	h.clearRefreshCookie(c)
	// 200 with a body rather than 204: a client that just lost its credentials
	// benefits from a definite "yes, that worked".
	return response.OK(c, dto.SignedOut{Message: "Signed out."})
}

// SignOutEverywhere revokes every session the caller holds.
func (h *Auth) SignOutEverywhere(c fiber.Ctx) error {
	user := middleware.UserFrom(c)
	if user == nil {
		return response.Fail(c, domain.ErrUnauthorized)
	}

	if err := h.svc.SignOutEverywhere(c.Context(), user.ID); err != nil {
		return response.Fail(c, err)
	}

	h.clearRefreshCookie(c)
	return response.OK(c, dto.SignedOut{Message: "Signed out on every device."})
}

// Me returns the authenticated user.
func (h *Auth) Me(c fiber.Ctx) error {
	user := middleware.UserFrom(c)
	if user == nil {
		return response.Fail(c, domain.ErrUnauthorized)
	}
	return response.OK(c, dto.AccountFrom(*user))
}

// Sessions lists the caller's active devices.
func (h *Auth) Sessions(c fiber.Ctx) error {
	principal := middleware.PrincipalFrom(c)
	if principal == nil {
		return response.Fail(c, domain.ErrUnauthorized)
	}

	sessions, err := h.svc.Sessions(c.Context(), principal.User.ID)
	if err != nil {
		return response.Fail(c, err)
	}

	out := make([]dto.SessionSummary, 0, len(sessions))
	for _, session := range sessions {
		// The current session is marked from the access token's `sid` claim, not
		// from anything the client sent. A device-management screen without it
		// puts a "revoke" button next to the session you are reading it on, with
		// nothing to distinguish it from the others.
		out = append(out, dto.SessionSummaryFrom(session, session.ID == principal.SessionID))
	}
	return response.OK(c, out)
}

// RevokeSession ends one of the caller's sessions.
func (h *Auth) RevokeSession(c fiber.Ctx) error {
	principal := middleware.PrincipalFrom(c)
	if principal == nil {
		return response.Fail(c, domain.ErrUnauthorized)
	}

	id, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return response.Fail(c, domain.NewValidationError(domain.FieldError{
			Field: "id", Message: "is not a valid id",
		}))
	}

	// The use case scopes the lookup to the caller's own sessions, so this cannot
	// revoke somebody else's by guessing a UUID.
	if err := h.svc.RevokeSession(c.Context(), principal.User.ID, id); err != nil {
		return response.Fail(c, err)
	}

	/*
	 Revoking the session you are ON is a sign-out, and has to behave like one.

	 Killing only the refresh token would leave the access token in the client's
	 memory working for up to fifteen more minutes — so the screen would show the
	 session gone while the API kept serving it. Denylisting the JTI and clearing
	 the cookie closes both halves.
	*/
	if id == principal.SessionID {
		h.svc.DenyToken(c.Context(), principal.TokenID, principal.ExpiresAt)
		h.clearRefreshCookie(c)
		return response.OK(c, dto.SignedOut{Message: "Signed out on this device."})
	}
	return response.OK(c, dto.SignedOut{Message: "Session revoked."})
}

// ---------------------------------------------------------------------------
// cookies
// ---------------------------------------------------------------------------

func (h *Auth) cookieName() string {
	if h.cookieSecure {
		return refreshCookieName
	}
	return devRefreshCookieName
}

func (h *Auth) setRefreshCookie(c fiber.Ctx, token string, expires time.Time) {
	c.Cookie(&fiber.Cookie{
		Name:  h.cookieName(),
		Value: token,

		// Unreadable by JavaScript. This is the whole defence: an XSS that
		// exfiltrates everything reachable from the page still cannot take the
		// long-lived credential.
		HTTPOnly: true,

		// HTTPS only in production. Without it the token crosses the network in
		// plain text on any http request to the domain.
		Secure: h.cookieSecure,

		/*
		 SameSite=Lax, not Strict and not None.

		 Strict would break the sign-in redirect flow: a browser arriving from an
		 external link does not send a Strict cookie on the first request, so the
		 session would appear dead until a second navigation.

		 None would send it cross-site to anyone who can make the browser issue a
		 request, which is the CSRF condition this is meant to avoid.

		 Lax sends it on top-level navigations and withholds it from cross-site
		 subrequests, which is exactly right for a refresh endpoint.
		*/
		SameSite: fiber.CookieSameSiteLaxMode,

		/*
		 Path. With the `__Host-` prefix the browser REQUIRES Path=/ — a narrower
		 path makes the cookie invalid and it is silently dropped, which presents
		 as "sign-in does nothing" and is miserable to diagnose.

		 Scoping is therefore done by the prefix's other guarantees (no Domain, so
		 no subdomain can set it) rather than by path.
		*/
		Path: "/",

		Expires: expires,
	})
}

func (h *Auth) clearRefreshCookie(c fiber.Ctx) {
	// Every attribute has to match the cookie being replaced, or the browser
	// treats this as a DIFFERENT cookie and the original survives. That is the
	// classic "logout does not log out" bug.
	c.Cookie(&fiber.Cookie{
		Name:     h.cookieName(),
		Value:    "",
		HTTPOnly: true,
		Secure:   h.cookieSecure,
		SameSite: fiber.CookieSameSiteLaxMode,
		Path:     "/",
		// In the past, and MaxAge -1: browsers vary in which they honour, and
		// setting both is the reliable way to delete a cookie.
		Expires: time.Unix(0, 0),
		MaxAge:  -1,
	})
}
