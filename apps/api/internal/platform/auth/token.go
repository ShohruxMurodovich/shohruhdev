package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

/*
Tokens.

── THE TWO TOKENS DO DIFFERENT JOBS AND ARE BUILT DIFFERENTLY ──

The ACCESS token is a signed JWT with a 15-minute life. It is stateless on
purpose: verifying it is a signature check with no database round trip, which is
what makes it cheap enough to check on every request. The cost of statelessness
is that it cannot be revoked directly — hence the denylist, and hence the short
life that bounds how long a revoked one keeps working.

The REFRESH token is NOT a JWT. It is 32 random bytes, and only its SHA-256 hash
is stored. That asymmetry is deliberate:

  - A JWT refresh token would carry its own claims, so a stolen one is valid
    until it expires and there is nothing to check it against.
  - An opaque random token means the database row IS the token's validity. Revoke
    the row and the token is dead immediately.
  - Storing only the hash means a database leak does not hand an attacker a set
    of live sessions.

There is no reason for a refresh token to be self-describing. It is presented to
one endpoint, which has a database.
*/

// Errors returned by Verify.
var (
	ErrTokenInvalid = errors.New("token is invalid")
	ErrTokenExpired = errors.New("token has expired")
)

// Claims are what an access token carries.
//
// Deliberately minimal. Roles and permissions are NOT in here: a token minted
// before a role was revoked would keep asserting it for its whole life, and
// fifteen minutes of stale authorisation is fifteen minutes too many for an admin
// panel. The subject is looked up per request instead, which costs one indexed
// read against a table with a handful of rows.
type Claims struct {
	jwt.RegisteredClaims

	/*
	 SessionID binds this access token to the refresh session that produced it.

	 Named `sid` because OIDC already defines that claim to mean exactly this,
	 and inventing a private name for a standard concept is how a token stops
	 being readable by anything but its own service.

	 It is what lets the sessions screen mark "this device" without asking the
	 browser which session it is on — a question only the browser could answer,
	 which means a question an attacker could answer differently.
	*/
	SessionID string `json:"sid"`
}

// Issuer signs and verifies access tokens.
type Issuer struct {
	secret   []byte
	ttl      time.Duration
	issuer   string
	audience string
	nowFn    func() time.Time
}

// IssuerConfig configures an Issuer.
type IssuerConfig struct {
	Secret   string
	TTL      time.Duration
	Issuer   string
	Audience string
	// Now is injectable so expiry can be tested without sleeping.
	Now func() time.Time
}

// ErrWeakSecret is returned when the signing secret is too short to be safe.
var ErrWeakSecret = errors.New("the JWT signing secret must be at least 32 bytes")

// NewIssuer constructs an Issuer, refusing a secret that cannot secure HS256.
//
// HMAC-SHA256's security is bounded by the key length. A 12-character secret is
// brute-forceable offline against any token the attacker holds, at which point
// they can mint an admin token. Failing at boot is the only place this can be
// caught — a running service cannot tell a weak secret from a strong one.
func NewIssuer(cfg IssuerConfig) (*Issuer, error) {
	if len(cfg.Secret) < 32 {
		return nil, fmt.Errorf("%w (got %d)", ErrWeakSecret, len(cfg.Secret))
	}
	now := cfg.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &Issuer{
		secret:   []byte(cfg.Secret),
		ttl:      cfg.TTL,
		issuer:   cfg.Issuer,
		audience: cfg.Audience,
		nowFn:    now,
	}, nil
}

// Issued is a freshly minted access token.
type Issued struct {
	Token     string
	JTI       string
	ExpiresAt time.Time
}

// Issue mints an access token for a subject, bound to a session.
//
// The session must already have an ID when this is called. That ordering is
// deliberate: the ID is generated app-side (UUIDv7), so it is knowable before the
// row exists, and minting a token that references a session created afterwards is
// cheaper than writing the row, reading the ID back, and then signing.
func (i *Issuer) Issue(subject, sessionID uuid.UUID) (Issued, error) {
	now := i.nowFn()
	expires := now.Add(i.ttl)

	// A unique JTI per token, so a single token can be denylisted without
	// invalidating every token the same user holds.
	jti := uuid.NewString()

	claims := Claims{
		SessionID: sessionID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject.String(),
			ID:        jti,
			Issuer:    i.issuer,
			Audience:  jwt.ClaimStrings{i.audience},
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expires),
		},
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(i.secret)
	if err != nil {
		return Issued{}, fmt.Errorf("auth: sign token: %w", err)
	}
	return Issued{Token: signed, JTI: jti, ExpiresAt: expires}, nil
}

// Verify parses and validates an access token, returning its claims.
func (i *Issuer) Verify(token string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(
		token,
		&Claims{},
		func(t *jwt.Token) (any, error) {
			/*
			 THE ALGORITHM CHECK IS THE WHOLE POINT OF THIS CALLBACK.

			 Without it, an attacker changes the header to alg=none and the
			 library — being asked only for a key — happily accepts an unsigned
			 token. That is the single most exploited JWT vulnerability there is.

			 Asserting the concrete type rather than the family also rejects the
			 RS256→HS256 confusion attack, where a token signed with the public
			 key as an HMAC secret verifies against a service expecting RSA.
			*/
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("%w: unexpected signing method %v", ErrTokenInvalid, t.Header["alg"])
			}
			return i.secret, nil
		},
		// Belt and braces: the parser is ALSO told the only acceptable algorithm,
		// so the check above cannot be defeated by a future refactor of the
		// callback.
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(i.issuer),
		jwt.WithAudience(i.audience),
		// No leeway. A 15-minute token does not need clock tolerance, and leeway
		// is a window in which an expired token still works.
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(i.nowFn),
	)

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			// Distinguished from "invalid" so the client knows to refresh rather
			// than to re-authenticate.
			return nil, ErrTokenExpired
		}
		return nil, fmt.Errorf("%w: %w", ErrTokenInvalid, err)
	}

	claims, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, ErrTokenInvalid
	}
	if claims.Subject == "" || claims.ID == "" || claims.SessionID == "" {
		/*
		 A token missing any of the three identifying claims is refused.

		 Subject: cannot be authorised. JTI: cannot be revoked. SID: cannot be
		 tied back to a session, so "sign out this device" could never reach it.

		 Refusing on a missing SID means tokens minted by an older build stop
		 working at deploy. That is a single 401 followed by the client's normal
		 refresh — the recovery path it already has — and the alternative is
		 accepting unbindable tokens forever to avoid one round trip.
		*/
		return nil, ErrTokenInvalid
	}
	return claims, nil
}

// TTL exposes the configured lifetime, so the handler can tell the client when to
// refresh rather than making it decode the token to find out.
func (i *Issuer) TTL() time.Duration { return i.ttl }

// ---------------------------------------------------------------------------
// refresh tokens
// ---------------------------------------------------------------------------

// RefreshTokenBytes is the entropy in a refresh token.
//
// 32 bytes = 256 bits. Far beyond brute force, and the same size as the SHA-256
// that indexes it.
const RefreshTokenBytes = 32

// NewRefreshToken returns a random token and the hash to store.
//
// The RAW token goes to the client and is never persisted; the HASH goes to the
// database and is never sent. That split is what makes a leaked `sessions` table
// useless to an attacker.
func NewRefreshToken() (raw string, hash string, err error) {
	buffer := make([]byte, RefreshTokenBytes)
	if _, err := rand.Read(buffer); err != nil {
		// crypto/rand failing means the OS entropy source is broken, which is not
		// a condition to paper over with a fallback.
		return "", "", fmt.Errorf("auth: read random bytes: %w", err)
	}

	// base64url, so the value is safe in a cookie without escaping.
	raw = base64.RawURLEncoding.EncodeToString(buffer)
	return raw, HashRefreshToken(raw), nil
}

// HashRefreshToken hashes a refresh token for storage and lookup.
//
// Plain SHA-256, not bcrypt — and that is correct here, unlike for a password.
// A refresh token is 256 bits of uniform randomness, so there is no dictionary to
// attack and nothing for a slow hash to protect against; the only requirement is
// that the stored form cannot be reversed. Using bcrypt would also make lookup
// impossible: the column is indexed and looked up by exact value, and bcrypt
// salts every digest differently.
func HashRefreshToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
