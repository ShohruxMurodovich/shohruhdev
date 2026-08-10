package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestHashAndVerifyRoundTrip(t *testing.T) {
	t.Parallel()

	const password = "a-perfectly-reasonable-passphrase"
	hash, err := Hash(password)
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}

	if err := Verify(hash, password); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if err := Verify(hash, password+"x"); !errors.Is(err, ErrMismatch) {
		t.Fatalf("a wrong password returned %v, want ErrMismatch", err)
	}

	// The hash must not be the password, and must not contain it.
	if strings.Contains(hash, password) {
		t.Fatal("the hash contains the plaintext")
	}
	// Two hashes of the same password must differ: bcrypt salts per call, and
	// identical digests would let an attacker spot shared passwords across
	// accounts from a database dump alone.
	second, err := Hash(password)
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if second == hash {
		t.Fatal("two hashes of the same password are identical; the salt is not being applied")
	}
}

// TestHashUsesTheConfiguredCost pins the cost into the digest, where it is
// readable. The schema's password_hash column is CHECK-constrained to 60
// characters, which is bcrypt's output length — so this also guards against
// swapping in an algorithm whose output would not fit.
func TestHashUsesTheConfiguredCost(t *testing.T) {
	t.Parallel()

	hash, err := Hash("a-perfectly-reasonable-passphrase")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}

	if len(hash) != 60 {
		t.Fatalf("digest is %d characters; the schema CHECK pins it at 60", len(hash))
	}
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		t.Fatalf("bcrypt.Cost: %v", err)
	}
	if cost != Cost {
		t.Fatalf("cost = %d, want %d", cost, Cost)
	}
	// A floor, not an equality: raising Cost is fine, lowering it below the
	// current OWASP guidance is what this catches.
	if Cost < 10 {
		t.Fatalf("Cost is %d, which is below any current recommendation", Cost)
	}
}

/*
TestValidateBoundsTheLength covers the two ends, for different reasons.

The minimum is policy. The MAXIMUM is a correctness bug waiting to happen:
bcrypt silently truncates at 72 bytes, so without an explicit limit,
"<72 bytes>hunter2" and "<72 bytes>anything-else" are the same password — and
nothing anywhere reports a problem.
*/
func TestValidateBoundsTheLength(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		password string
		wantErr  error
	}{
		"empty":            {"", ErrPasswordTooShort},
		"one under":        {strings.Repeat("x", MinPasswordLen-1), ErrPasswordTooShort},
		"exactly minimum":  {strings.Repeat("x", MinPasswordLen), nil},
		"exactly maximum":  {strings.Repeat("x", MaxPasswordLen), nil},
		"one over":         {strings.Repeat("x", MaxPasswordLen+1), ErrPasswordTooLong},
		"far over":         {strings.Repeat("x", 500), ErrPasswordTooLong},
		"comfortably fine": {"a-perfectly-reasonable-passphrase", nil},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			err := Validate(tc.password)
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}
			// And Hash must refuse it too, not just Validate.
			if _, err := Hash(tc.password); !errors.Is(err, tc.wantErr) {
				t.Fatalf("Hash accepted a password Validate rejects (err=%v)", err)
			}
		})
	}
}

// TestMaxLengthIsMeasuredInBytes is the multi-byte trap. Counting runes would let
// a 72-rune passphrase of Cyrillic — 144 bytes — through, and bcrypt would
// silently keep the first 72 bytes of it.
func TestMaxLengthIsMeasuredInBytes(t *testing.T) {
	t.Parallel()

	// 40 Cyrillic characters: 40 runes, 80 bytes. Over the limit by bytes,
	// under it by runes.
	password := strings.Repeat("ы", 40)
	if len([]rune(password)) > MaxPasswordLen {
		t.Fatalf("test is wrong: %d runes is already over the limit", len([]rune(password)))
	}
	if len(password) <= MaxPasswordLen {
		t.Fatalf("test is wrong: %d bytes is not over the limit", len(password))
	}

	if err := Validate(password); !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("an %d-byte password passed validation (err=%v); bcrypt would "+
			"have truncated it at %d", len(password), err, MaxPasswordLen)
	}
}

func TestVerifyRejectsAnEmptyHash(t *testing.T) {
	t.Parallel()

	// An OAuth-only account has no password hash. It must be unauthenticable by
	// password rather than authenticable by ANY password, which is what a naive
	// bcrypt call against "" would risk.
	if err := Verify("", "anything at all"); !errors.Is(err, ErrMismatch) {
		t.Fatalf("got %v, want ErrMismatch", err)
	}
	if err := Verify("", ""); !errors.Is(err, ErrMismatch) {
		t.Fatalf("an empty password against an empty hash returned %v", err)
	}
	// A corrupt digest is an error, not a match.
	if err := Verify("not-a-bcrypt-digest", "anything at all"); err == nil {
		t.Fatal("a malformed hash verified successfully")
	}
}

/*
TestVerifyDummyCostsWhatARealVerifyCosts is what makes the use case's
enumeration defence real.

VerifyDummy is called when no user matched. If it were cheap — a no-op, or a
comparison against a cost-4 digest — the unknown-address path would still return
faster than the real one, and the oracle the use case is defending against would
be right back.
*/
func TestVerifyDummyCostsWhatARealVerifyCosts(t *testing.T) {
	if testing.Short() {
		t.Skip("bcrypt at cost 12 is deliberately slow; skipped under -short")
	}
	t.Parallel()

	const password = "a-perfectly-reasonable-passphrase"
	hash, err := Hash(password)
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}

	// The minimum of several runs: a scheduler hiccup can only make a sample
	// slower, so the floor is the honest measure of how little work a path does.
	fastest := func(fn func()) time.Duration {
		best := time.Duration(1<<63 - 1)
		for range 3 {
			start := time.Now()
			fn()
			if d := time.Since(start); d < best {
				best = d
			}
		}
		return best
	}

	genuine := fastest(func() { _ = Verify(hash, "the-wrong-password") })
	dummy := fastest(func() { VerifyDummy("the-wrong-password") })

	t.Logf("real verify: %v   dummy verify: %v   ratio %.2f",
		genuine, dummy, float64(dummy)/float64(genuine))

	if dummy < genuine/2 {
		t.Fatalf("VerifyDummy took %v against %v for a real verify: it is not "+
			"doing comparable work, so the unknown-account path stays fast and "+
			"sign-in enumerates accounts", dummy, genuine)
	}
}

func TestNeedsRehash(t *testing.T) {
	t.Parallel()

	current, err := Hash("a-perfectly-reasonable-passphrase")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if NeedsRehash(current) {
		t.Error("a hash at the current cost was reported as needing a rehash")
	}

	weaker, err := HashWithCost("a-perfectly-reasonable-passphrase", Cost-2)
	if err != nil {
		t.Fatalf("HashWithCost: %v", err)
	}
	if !NeedsRehash(weaker) {
		t.Error("a below-cost hash was not flagged; it would stay below cost forever")
	}

	// A digest that cannot be parsed reports FALSE, and deliberately: it is a
	// corrupt row, not an out-of-date one. Reporting true would have the next
	// sign-in overwrite it — destroying the evidence of whatever produced it.
	//
	// The path is unreachable anyway: Verify fails on an unparseable digest with
	// an error rather than ErrMismatch, so sign-in returns before it ever asks
	// about a rehash. This pins the safe answer for the day that changes.
	if NeedsRehash("not-a-bcrypt-digest") {
		t.Error("a corrupt hash was queued for replacement on the next sign-in")
	}
}

func TestHashWithCostRefusesAnInvalidPassword(t *testing.T) {
	t.Parallel()

	// The cost parameter must not be a way around validation.
	if _, err := HashWithCost("short", 4); !errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("got %v, want ErrPasswordTooShort", err)
	}
}
