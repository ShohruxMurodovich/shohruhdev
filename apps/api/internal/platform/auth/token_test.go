package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	testSecret   = "a-signing-secret-that-is-at-least-32-bytes-long"
	testIssuer   = "https://shohruhdev.test"
	testAudience = "https://shohruhdev.test"
)

func testIssuerAt(t *testing.T, now time.Time) *Issuer {
	t.Helper()
	issuer, err := NewIssuer(IssuerConfig{
		Secret:   testSecret,
		TTL:      15 * time.Minute,
		Issuer:   testIssuer,
		Audience: testAudience,
		Now:      func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewIssuer: %v", err)
	}
	return issuer
}

// ---------------------------------------------------------------------------
// construction
// ---------------------------------------------------------------------------

// TestNewIssuerRefusesAWeakSecret is the boot-time guard. HMAC-SHA256's security
// is bounded by its key length, and a short secret is brute-forceable offline
// against any token an attacker already holds — after which they mint their own
// admin token. A running service cannot tell a weak secret from a strong one, so
// startup is the only place this can be caught.
func TestNewIssuerRefusesAWeakSecret(t *testing.T) {
	t.Parallel()

	for name, secret := range map[string]string{
		"empty":        "",
		"short":        "hunter2",
		"one shy":      strings.Repeat("x", 31),
		"exactly 32":   strings.Repeat("x", 32),
		"comfortably":  testSecret,
		"placeholder":  "CHANGE_ME_dev_only_access_secret",
		"just numbers": "12345678901234567890123456789012",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewIssuer(IssuerConfig{Secret: secret, TTL: time.Minute})
			tooShort := len(secret) < 32
			if tooShort && !errors.Is(err, ErrWeakSecret) {
				t.Fatalf("a %d-byte secret was accepted", len(secret))
			}
			if !tooShort && err != nil {
				t.Fatalf("a %d-byte secret was refused: %v", len(secret), err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// round trip
// ---------------------------------------------------------------------------

func TestIssueAndVerifyRoundTrip(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	issuer := testIssuerAt(t, now)

	subject, session := uuid.New(), uuid.New()
	issued, err := issuer.Issue(subject, session)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	claims, err := issuer.Verify(issued.Token)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}

	if claims.Subject != subject.String() {
		t.Errorf("sub = %q, want %q", claims.Subject, subject)
	}
	if claims.SessionID != session.String() {
		t.Errorf("sid = %q, want %q", claims.SessionID, session)
	}
	if claims.ID != issued.JTI {
		t.Errorf("jti = %q, want %q", claims.ID, issued.JTI)
	}
	if got := issued.ExpiresAt; !got.Equal(now.Add(15 * time.Minute)) {
		t.Errorf("expiry = %v, want %v", got, now.Add(15*time.Minute))
	}

	// Two tokens for the same subject must have different JTIs, or denylisting
	// one revokes every token that user holds.
	second, err := issuer.Issue(subject, session)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if second.JTI == issued.JTI {
		t.Error("two tokens share a JTI; revoking one would revoke both")
	}
}

// ---------------------------------------------------------------------------
// forgery
// ---------------------------------------------------------------------------

/*
TestVerifyRejectsAlgNone is the single most exploited JWT vulnerability there is.

The attack: take a valid token, rewrite the header to {"alg":"none"}, drop the
signature, keep the payload. A library asked only "what key should I use?" will
happily report the token as valid, because `none` needs no key.

The defence is asserting the concrete signing method inside the keyfunc, and it
only works if it is actually there — which is what this test is for.
*/
func TestVerifyRejectsAlgNone(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	issuer := testIssuerAt(t, now)
	issued, err := issuer.Issue(uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	payload := strings.Split(issued.Token, ".")[1]
	b64 := func(v any) string {
		raw, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(raw)
	}

	forgeries := map[string]string{
		// The classic: alg=none, empty signature.
		"none, empty signature": b64(map[string]string{"alg": "none", "typ": "JWT"}) +
			"." + payload + ".",
		// Some parsers only reject the LOWERCASE spelling.
		"None, mixed case": b64(map[string]string{"alg": "None", "typ": "JWT"}) +
			"." + payload + ".",
		"NONE, upper case": b64(map[string]string{"alg": "NONE", "typ": "JWT"}) +
			"." + payload + ".",
		// alg=none but with the ORIGINAL signature still attached, which defeats
		// a check of the form "is the signature segment empty?".
		"none, signature retained": b64(map[string]string{"alg": "none", "typ": "JWT"}) +
			"." + payload + "." + strings.Split(issued.Token, ".")[2],
	}

	for name, token := range forgeries {
		t.Run(name, func(t *testing.T) {
			if _, err := issuer.Verify(token); !errors.Is(err, ErrTokenInvalid) {
				t.Fatalf("accepted an unsigned token (err=%v)", err)
			}
		})
	}
}

/*
TestVerifyRejectsAlgorithmConfusion covers the RS256→HS256 attack.

Where a service expects RS256, an attacker signs a token with HS256 using the
service's PUBLIC key as the HMAC secret. A verifier that trusts the header's
`alg` and looks up "the key" will verify it, because the public key is exactly
what it holds.

This service only ever uses HS256, so the mirror image is what matters here: a
token that claims RS256 must not be verified against the HMAC secret, and must
not be accepted merely because it parses.
*/
func TestVerifyRejectsAlgorithmConfusion(t *testing.T) {
	t.Parallel()

	issuer := testIssuerAt(t, time.Now().UTC())

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa key: %v", err)
	}

	claims := jwt.RegisteredClaims{
		Subject:   uuid.NewString(),
		ID:        uuid.NewString(),
		Issuer:    testIssuer,
		Audience:  jwt.ClaimStrings{testAudience},
		IssuedAt:  jwt.NewNumericDate(time.Now()),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}

	rs256, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
	if err != nil {
		t.Fatalf("sign RS256: %v", err)
	}
	if _, err := issuer.Verify(rs256); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("an RS256 token was accepted by an HS256 verifier (err=%v)", err)
	}

	// And the other family: HS512 is still HMAC, so the keyfunc's type assertion
	// passes — WithValidMethods is what rejects it. This is the belt to the
	// keyfunc's braces, and the reason both are there.
	hs512, err := jwt.NewWithClaims(jwt.SigningMethodHS512, claims).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatalf("sign HS512: %v", err)
	}
	if _, err := issuer.Verify(hs512); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("an HS512 token was accepted (err=%v)", err)
	}
}

func TestVerifyRejectsTamperedTokens(t *testing.T) {
	t.Parallel()

	issuer := testIssuerAt(t, time.Now().UTC())
	issued, err := issuer.Issue(uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	parts := strings.Split(issued.Token, ".")

	// A payload rewritten to name a different subject, with the original
	// signature left in place. This is what a signature check is for.
	elevated := base64.RawURLEncoding.EncodeToString([]byte(
		`{"sub":"` + uuid.NewString() + `","jti":"` + uuid.NewString() +
			`","sid":"` + uuid.NewString() + `","iss":"` + testIssuer +
			`","aud":["` + testAudience + `"],"exp":9999999999}`))

	cases := map[string]string{
		"empty":               "",
		"one segment":         parts[0],
		"two segments":        parts[0] + "." + parts[1],
		"four segments":       issued.Token + ".extra",
		"flipped signature":   parts[0] + "." + parts[1] + "." + flip(parts[2]),
		"truncated signature": parts[0] + "." + parts[1] + "." + parts[2][:len(parts[2])-2],
		"swapped subject":     parts[0] + "." + elevated + "." + parts[2],
		"not base64":          "!!!.???.***",
		"whitespace":          "   ",
	}

	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := issuer.Verify(token); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

// flip changes one character, so the signature no longer matches.
func flip(s string) string {
	if s == "" {
		return "x"
	}
	b := []byte(s)
	if b[0] == 'A' {
		b[0] = 'B'
	} else {
		b[0] = 'A'
	}
	return string(b)
}

// ---------------------------------------------------------------------------
// claim validation
// ---------------------------------------------------------------------------

func TestVerifyRejectsAForeignIssuerOrAudience(t *testing.T) {
	t.Parallel()

	ours := testIssuerAt(t, time.Now().UTC())

	// Same secret, different issuer and audience. This is the multi-tenant
	// mistake: two services sharing a signing secret, where a token minted for
	// one is accepted by the other unless iss/aud are checked.
	theirs, err := NewIssuer(IssuerConfig{
		Secret: testSecret, TTL: time.Hour,
		Issuer: "https://someone-else.test", Audience: "https://someone-else.test",
	})
	if err != nil {
		t.Fatalf("NewIssuer: %v", err)
	}

	foreign, err := theirs.Issue(uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if _, err := ours.Verify(foreign.Token); !errors.Is(err, ErrTokenInvalid) {
		t.Fatalf("a token for a different audience was accepted (err=%v)", err)
	}
}

// TestVerifyDistinguishesExpiredFromInvalid matters for the client, not the
// attacker: an expired token means "refresh", and an invalid one means "sign in
// again". Collapsing them sends a user with a perfectly good session back to the
// login screen every fifteen minutes.
func TestVerifyDistinguishesExpiredFromInvalid(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	issued, err := testIssuerAt(t, now).Issue(uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	// One second past expiry. No leeway is configured on purpose — leeway is a
	// window in which an expired token still works.
	later := testIssuerAt(t, now.Add(15*time.Minute+time.Second))
	if _, err := later.Verify(issued.Token); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("got %v, want ErrTokenExpired", err)
	}

	// One second before. Still valid.
	earlier := testIssuerAt(t, now.Add(15*time.Minute-time.Second))
	if _, err := earlier.Verify(issued.Token); err != nil {
		t.Fatalf("a token one second inside its life was rejected: %v", err)
	}
}

// TestVerifyRequiresTheIdentifyingClaims pins the three claims without which the
// token cannot do its job: sub (who), jti (revocation), sid (which session).
func TestVerifyRequiresTheIdentifyingClaims(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	issuer := testIssuerAt(t, now)

	// Signed with the REAL secret, so only the missing claim can reject these.
	sign := func(c Claims) string {
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(testSecret))
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		return token
	}
	base := func() Claims {
		return Claims{
			SessionID: uuid.NewString(),
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   uuid.NewString(),
				ID:        uuid.NewString(),
				Issuer:    testIssuer,
				Audience:  jwt.ClaimStrings{testAudience},
				IssuedAt:  jwt.NewNumericDate(now),
				ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			},
		}
	}

	// The control: a fully-formed token built this way must verify, or the
	// negative cases below would pass for the wrong reason.
	if _, err := issuer.Verify(sign(base())); err != nil {
		t.Fatalf("the control token did not verify: %v", err)
	}

	noSub := base()
	noSub.Subject = ""
	noJTI := base()
	noJTI.ID = ""
	noSID := base()
	noSID.SessionID = ""
	noExp := base()
	noExp.ExpiresAt = nil

	for name, claims := range map[string]Claims{
		"no subject":    noSub,
		"no jti":        noJTI,
		"no session id": noSID,
		"no expiry":     noExp,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := issuer.Verify(sign(claims)); !errors.Is(err, ErrTokenInvalid) {
				t.Fatalf("accepted (err=%v)", err)
			}
		})
	}
}

// TestVerifyRejectsANotYetValidToken guards the nbf claim. Without it a token
// minted with a future nbf — by a clock-skewed peer, or deliberately — would be
// usable before the moment it claims to become valid.
func TestVerifyRejectsANotYetValidToken(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	issued, err := testIssuerAt(t, now.Add(time.Hour)).Issue(uuid.New(), uuid.New())
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	if _, err := testIssuerAt(t, now).Verify(issued.Token); err == nil {
		t.Fatal("a token whose nbf is an hour away was accepted")
	}
}

// ---------------------------------------------------------------------------
// refresh tokens
// ---------------------------------------------------------------------------

func TestRefreshTokensAreUnpredictableAndStoredHashed(t *testing.T) {
	t.Parallel()

	const runs = 64
	raws := make(map[string]bool, runs)
	hashes := make(map[string]bool, runs)

	for range runs {
		raw, hash, err := NewRefreshToken()
		if err != nil {
			t.Fatalf("NewRefreshToken: %v", err)
		}
		if raws[raw] {
			t.Fatal("a refresh token repeated within 64 draws")
		}
		if hashes[hash] {
			t.Fatal("two refresh tokens hashed to the same value")
		}
		raws[raw], hashes[hash] = true, true

		// The stored value must not be the credential. A database read should
		// not be a credential dump.
		if hash == raw {
			t.Fatal("the hash is the raw token")
		}
		if strings.Contains(hash, raw) || strings.Contains(raw, hash) {
			t.Fatal("the hash contains the raw token")
		}
		// SHA-256 hex, not bcrypt: the lookup is by exact value on an indexed
		// column, which a per-row salt would make impossible.
		if len(hash) != 64 {
			t.Fatalf("hash is %d characters, want 64 hex", len(hash))
		}
		if HashRefreshToken(raw) != hash {
			t.Fatal("HashRefreshToken does not reproduce the stored hash")
		}
	}
}

func TestHashRefreshTokenIsDeterministic(t *testing.T) {
	t.Parallel()

	// Deterministic, because the refresh flow looks a session up BY the hash.
	// This is the one place a salted hash would be wrong: bcrypt's per-call salt
	// would produce a different digest every time and the lookup would never
	// match anything.
	token := "abc"
	first, second := HashRefreshToken(token), HashRefreshToken(token)
	if first != second {
		t.Fatal("the same token hashed to two values; the lookup could never match")
	}
	if first == HashRefreshToken("abd") {
		t.Fatal("two different tokens hashed alike")
	}
}
