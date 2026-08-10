package dto

import (
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/auth"
)

/*
Authentication wire shapes.

── WHAT IS NOT HERE ──

There is no field anywhere in this file for a password hash, and no mapper that
could produce one. domain.User carries `PasswordHash` because the repository has
to read it to verify a login; the DTO layer is where that stops. A hash leaked
through an API response is a set of candidates for an offline attack, and the only
reliable way to prevent it is for the serialised type to have nowhere to put it.

The refresh token is absent for the same reason. It goes out as an HttpOnly
cookie, set by the handler — never in a body a script could read.
*/

// SignInRequest is the sign-in body.
//
// Plain strings, no validation tags: the rules are business rules and live in the
// use case, matching every other request shape in this package.
type SignInRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Session is what a successful sign-in or refresh returns.
type Session struct {
	// AccessToken is held in memory by the client and sent as a Bearer header.
	AccessToken string `json:"access_token"`
	// ExpiresAt lets the client schedule a refresh instead of decoding the token
	// to find out when to.
	ExpiresAt string `json:"expires_at"`
	// ExpiresIn is the same fact in seconds, because a client scheduling a timer
	// wants a duration and computing one from two clocks invites skew bugs.
	ExpiresIn int     `json:"expires_in"`
	User      Account `json:"user"`
}

// SessionFrom maps the use-case result.
func SessionFrom(tokens *auth.Tokens) Session {
	return Session{
		AccessToken: tokens.AccessToken,
		ExpiresAt:   tokens.AccessExpiry.UTC().Format(time.RFC3339),
		ExpiresIn:   int(time.Until(tokens.AccessExpiry).Seconds()),
		User:        AccountFrom(tokens.User),
	}
}

// Account is the authenticated user, as the admin panel needs them.
type Account struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url,omitempty"`

	Roles []string `json:"roles"`
	/*
	 The FLATTENED permission set, not the roles' raw arrays.

	 The client needs to answer "may I show this button?", and making it resolve
	 roles to permissions means reimplementing the authorisation rules in the
	 browser — where they will drift from the server's copy. Sending the resolved
	 set means the UI and the API agree by construction.

	 It is a display aid only. Every one of these is checked again server-side;
	 hiding a button is not access control.
	*/
	Permissions []string `json:"permissions"`

	LastLoginAt string `json:"last_login_at,omitempty"`
}

// AccountFrom maps a domain user.
func AccountFrom(u domain.User) Account {
	roles := make([]string, 0, len(u.Roles))
	// A set, because two roles commonly grant the same permission and a client
	// rendering a list would show it twice.
	seen := make(map[string]struct{})
	permissions := make([]string, 0)

	for _, role := range u.Roles {
		roles = append(roles, role.Name)
		for _, permission := range role.Permissions {
			if _, dup := seen[permission]; dup {
				continue
			}
			seen[permission] = struct{}{}
			permissions = append(permissions, permission)
		}
	}

	out := Account{
		ID:          u.ID.String(),
		Email:       u.Email,
		Name:        u.Name,
		AvatarURL:   u.AvatarURL,
		Roles:       roles,
		Permissions: permissions,
	}
	if u.LastLoginAt != nil {
		out.LastLoginAt = u.LastLoginAt.UTC().Format(time.RFC3339)
	}
	return out
}

// SignedOut is the acknowledgement for the sign-out endpoints.
type SignedOut struct {
	Message string `json:"message"`
}

// SessionSummary is one active device, for the sessions screen.
//
// The token hash is absent. It is not a secret in the sense the raw token is —
// it cannot be presented as a credential — but it is the database's lookup key,
// and there is no reason for a browser to hold one.
type SessionSummary struct {
	ID string `json:"id"`
	// UserAgent as sent. Not parsed into "Chrome on macOS": UA parsing needs a
	// dependency and a table that goes stale, and the raw string is what an
	// operator investigating a suspicious session actually wants.
	UserAgent string `json:"user_agent,omitempty"`
	// IP the session was created from. Shown to its own owner and nobody else —
	// which is what makes it a security feature rather than a privacy problem:
	// an unfamiliar address is the signal that a session is not yours.
	IP        string `json:"ip,omitempty"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
	// Current marks the session the caller is making this request on.
	//
	// Always serialised, never omitempty. A missing field and a false one are the
	// same value in JavaScript, but a UI that has to distinguish "not the current
	// session" from "the server did not say" cannot, and the safe reading of an
	// absent flag is the one that lets you revoke your own session unwarned.
	Current bool `json:"current"`
}

// SessionSummaryFrom maps a session. The caller decides which one is current,
// because only it has read the access token's `sid` claim.
func SessionSummaryFrom(s domain.Session, current bool) SessionSummary {
	return SessionSummary{
		ID:        s.ID.String(),
		UserAgent: s.UserAgent,
		IP:        s.IP,
		CreatedAt: s.CreatedAt.UTC().Format(time.RFC3339),
		ExpiresAt: s.ExpiresAt.UTC().Format(time.RFC3339),
		Current:   current,
	}
}
