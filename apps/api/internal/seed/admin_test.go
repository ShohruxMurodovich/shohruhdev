package seed

import (
	"strings"
	"testing"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/auth"
)

// TestGeneratedPasswordIsUsable pins the two constraints that would turn a
// generated credential into a locked-out account. Both are silent failures: a
// short password is refused at the hash step with an error the operator sees, but
// one over 72 bytes is silently TRUNCATED by bcrypt, and the account then accepts
// a prefix of the printed password as well as the whole thing.
func TestGeneratedPasswordIsUsable(t *testing.T) {
	t.Parallel()

	pw, err := generatePassword()
	if err != nil {
		t.Fatalf("generatePassword: %v", err)
	}

	if got := len(pw); got != passwordLength {
		t.Errorf("length = %d, want %d", got, passwordLength)
	}
	if len(pw) < auth.MinPasswordLen {
		t.Errorf("generated password is shorter than the minimum the hasher accepts (%d < %d)",
			len(pw), auth.MinPasswordLen)
	}
	// Byte length, not rune count: bcrypt truncates at 72 BYTES. The alphabet is
	// ASCII so the two coincide today, and this asserts the property that matters
	// rather than the coincidence.
	if len(pw) > auth.MaxPasswordLen {
		t.Errorf("generated password exceeds bcrypt's truncation point (%d > %d)",
			len(pw), auth.MaxPasswordLen)
	}

	// The real proof: it survives a hash/verify round trip through the same code
	// path sign-in uses.
	if err := auth.Validate(pw); err != nil {
		t.Fatalf("generated password fails validation: %v", err)
	}
	hash, err := auth.Hash(pw)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if err := auth.Verify(hash, pw); err != nil {
		t.Fatalf("generated password does not verify against its own hash: %v", err)
	}
}

// TestPasswordAlphabetExcludesAmbiguousGlyphs guards the property the alphabet
// was written for. It is the kind of constant somebody "tidies" back to a full
// base62 set later, and the cost lands on whoever has to retype it from a
// terminal.
func TestPasswordAlphabetExcludesAmbiguousGlyphs(t *testing.T) {
	t.Parallel()

	for _, c := range "0O1lI" {
		if strings.ContainsRune(passwordAlphabet, c) {
			t.Errorf("alphabet contains the ambiguous glyph %q", c)
		}
	}

	seen := map[rune]bool{}
	for _, c := range passwordAlphabet {
		if seen[c] {
			t.Errorf("alphabet repeats %q, which skews the distribution toward it", c)
		}
		seen[c] = true
	}
}

// TestPasswordsDiffer is a smoke test against the classic mistake of seeding a
// PRNG once and handing out the same value to every deployment.
func TestPasswordsDiffer(t *testing.T) {
	t.Parallel()

	const runs = 32
	seen := make(map[string]bool, runs)
	for range runs {
		pw, err := generatePassword()
		if err != nil {
			t.Fatalf("generatePassword: %v", err)
		}
		if seen[pw] {
			t.Fatalf("generatePassword returned a duplicate within %d runs", runs)
		}
		seen[pw] = true
	}
}
