// Package auth holds the cryptographic primitives for authentication: password
// hashing and token issuing. Kept in platform rather than in a use case because
// both are infrastructure — the business rule is "verify the password", not
// "compute a bcrypt digest with cost 12".
package auth

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

/*
Password hashing.

── WHY BCRYPT AND NOT ARGON2ID ──

Argon2id is the better algorithm and would be the choice on a greenfield schema.
It is not the choice here, because the schema already pinned this:

	CONSTRAINT users_password_hash_shape CHECK (
	    password_hash = '' OR length(password_hash) = 60
	)

Sixty characters is bcrypt's fixed output length. Argon2id's encoded form is
~95 characters and varies with its parameters, so storing one would be rejected
by the database. Changing the constraint is a migration and a decision about
rehashing every existing account; bcrypt at cost 12 is not the weak link in this
system. The constraint also earns its keep either way: it is what catches a
plaintext password written to the column by mistake.
*/

// Cost is bcrypt's work factor.
//
// 12 is roughly 250 ms on current server hardware — deliberately slow, because
// the whole point of a password hash is that an attacker who steals the table
// cannot test candidates quickly. bcrypt's default of 10 was chosen in 1999.
//
// The ceiling is practical rather than cryptographic: a login that takes a second
// invites someone to "optimise" it back down.
const Cost = 12

// MaxPasswordLen caps input length.
//
// ── THIS IS A REAL VULNERABILITY, NOT A FORMALITY ──
//
// bcrypt silently truncates at 72 BYTES. Without a cap, a 10 MB password field
// is 10 MB of hashing work per request — a trivially cheap denial of service —
// and worse, two different long passwords that share their first 72 bytes are
// the same password as far as bcrypt is concerned.
//
// Rejecting above 72 makes the truncation impossible rather than silent.
const MaxPasswordLen = 72

// MinPasswordLen is the shortest password accepted.
//
// Twelve, not eight. Length is the only property that reliably resists an offline
// attack; composition rules ("one uppercase, one symbol") mostly produce
// Password1! and a note on a monitor.
const MinPasswordLen = 12

var (
	// ErrPasswordTooShort and ErrPasswordTooLong are returned by Validate.
	ErrPasswordTooShort = fmt.Errorf("password must be at least %d characters", MinPasswordLen)
	ErrPasswordTooLong  = fmt.Errorf("password must be at most %d bytes", MaxPasswordLen)
	// ErrMismatch means the password does not match the hash.
	ErrMismatch = errors.New("password does not match")
)

// Validate checks a candidate password before hashing it.
func Validate(password string) error {
	// Runes for the lower bound, BYTES for the upper: bcrypt counts bytes, and a
	// 72-rune password in Cyrillic is 144 bytes and would be truncated.
	if utf8.RuneCountInString(password) < MinPasswordLen {
		return ErrPasswordTooShort
	}
	if len(password) > MaxPasswordLen {
		return ErrPasswordTooLong
	}
	return nil
}

// Hash produces a bcrypt digest at the package's current cost.
//
// This is what application code calls. The cost is not a parameter here on
// purpose: a caller that can choose it is a caller that can choose a cheap one,
// and the whole value of a single constant is that raising it raises it
// everywhere.
func Hash(password string) (string, error) {
	return HashWithCost(password, Cost)
}

// HashWithCost produces a digest at an explicit cost.
//
// Exists for two callers and no others: benchmarks that measure how the cost
// tracks hardware, and tests that need a below-current-cost hash to exercise the
// opportunistic-rehash path — which cannot be tested at all if every hash in
// existence is already current.
//
// Application code calls Hash.
func HashWithCost(password string, cost int) (string, error) {
	if err := Validate(password); err != nil {
		return "", err
	}

	digest, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("auth: hash password: %w", err)
	}
	return string(digest), nil
}

// Verify checks a password against a hash.
//
// ── THE TIMING PROPERTY IS THE POINT ──
//
// bcrypt's comparison is constant-time with respect to the digest, but the
// EXPENSIVE part is only reached when a hash exists. An account that does not
// exist would therefore return in microseconds while a real one takes 250 ms —
// which turns login into a user-enumeration oracle anyone can measure.
//
// The caller must hash against a dummy digest when the user is not found, and
// VerifyDummy exists for exactly that. It is easy to forget, which is why it is
// named and documented rather than left as a comment in the use case.
func Verify(hash, password string) error {
	if hash == "" {
		return ErrMismatch
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return ErrMismatch
		}
		return fmt.Errorf("auth: verify password: %w", err)
	}
	return nil
}

/*
dummyHash is a valid bcrypt digest of a string nobody knows.

Generated once at init rather than hardcoded, so it cannot be recognised in the
source and so it changes per process — neither matters much, but a hardcoded
digest in a public repository is the kind of thing that gets flagged by a scanner
and then explained in an issue thread.
*/
var dummyHash []byte

func init() {
	// Cost is the same as a real hash, or the timing defence does not work:
	// a cheaper dummy would return faster and the oracle would still be there.
	digest, err := bcrypt.GenerateFromPassword(
		[]byte("a-password-nobody-has-and-nobody-needs"), Cost,
	)
	if err != nil {
		// Unreachable: GenerateFromPassword only fails on an invalid cost, which
		// is a compile-time constant here. Panicking is right — a process that
		// cannot hash cannot authenticate anyone.
		panic("auth: cannot generate the dummy hash: " + err.Error())
	}
	dummyHash = digest
}

// VerifyDummy burns the same time a real verification would.
//
// Called when the account does not exist, so that a login attempt against an
// unknown address costs the same as one against a known address. Without it, the
// difference is measurable over a handful of requests and the login endpoint
// tells an attacker which email addresses have accounts.
//
// The result is discarded on purpose — this is a timing equaliser, not a check.
func VerifyDummy(password string) {
	_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
}

// NeedsRehash reports whether a stored hash was produced at a lower cost.
//
// Costs get raised as hardware improves. Rehashing on successful login is the
// only moment the plaintext is available, so a system that never checks this
// keeps every pre-existing account at whatever cost it was created with, forever.
func NeedsRehash(hash string) bool {
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		// An unparseable hash is not a rehash candidate; it is a corrupt row, and
		// treating it as "needs rehash" would replace it on the next login and
		// destroy the evidence.
		return false
	}
	return cost < Cost
}
