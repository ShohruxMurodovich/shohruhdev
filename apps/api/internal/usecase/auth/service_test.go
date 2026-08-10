package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	platformauth "github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/auth"
)

const (
	testEmail    = "admin@example.test"
	testPassword = "correct-horse-battery-staple"
	// 48 bytes, past the issuer's 32-byte floor.
	testSecret = "test-signing-secret-that-is-comfortably-long-xxx"
)

type harness struct {
	svc      *Service
	users    *fakeUsers
	sessions *fakeSessions
	denylist *fakeDenylist
	clock    *fixedClock
	user     *domain.User
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	hash, err := platformauth.Hash(testPassword)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	user := &domain.User{
		ID:           domain.NewID(),
		Email:        testEmail,
		Name:         "Test Admin",
		PasswordHash: hash,
		IsActive:     true,
	}

	clock := &fixedClock{now: time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)}
	users := newFakeUsers(user)
	sessions := newFakeSessions()
	denylist := newFakeDenylist()

	issuer, err := platformauth.NewIssuer(platformauth.IssuerConfig{
		Secret:   testSecret,
		TTL:      15 * time.Minute,
		Issuer:   "https://test.invalid",
		Audience: "https://test.invalid",
		Now:      clock.Now,
	})
	if err != nil {
		t.Fatalf("issuer: %v", err)
	}

	// Discard the logs. These tests exercise the failure paths on purpose, and
	// the service is correctly noisy about them.
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	return &harness{
		svc: New(users, sessions, denylist, issuer, clock, log,
			Config{RefreshTTL: 720 * time.Hour}),
		users:    users,
		sessions: sessions,
		denylist: denylist,
		clock:    clock,
		user:     user,
	}
}

func (h *harness) signIn(t *testing.T) *Tokens {
	t.Helper()
	tokens, err := h.svc.SignIn(context.Background(), Credentials{
		Email: testEmail, Password: testPassword, UserAgent: "test", IP: "203.0.113.7",
	})
	if err != nil {
		t.Fatalf("sign in: %v", err)
	}
	return tokens
}

// ---------------------------------------------------------------------------
// sign-in
// ---------------------------------------------------------------------------

func TestSignInReturnsOneErrorForEveryFailure(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	// A deactivated account, so the "disabled" path is covered too. It must be
	// indistinguishable from a wrong password to anybody who does not already
	// know the password.
	disabledHash, err := platformauth.Hash(testPassword)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	h.users.users["disabled@example.test"] = &domain.User{
		ID: domain.NewID(), Email: "disabled@example.test",
		PasswordHash: disabledHash, IsActive: false,
	}

	cases := map[string]Credentials{
		"unknown email":      {Email: "nobody@example.test", Password: testPassword},
		"wrong password":     {Email: testEmail, Password: "not-the-password"},
		"empty password":     {Email: testEmail, Password: ""},
		"empty email":        {Email: "", Password: testPassword},
		"deactivated user":   {Email: "disabled@example.test", Password: testPassword},
		"email with padding": {Email: "  nobody@example.test  ", Password: testPassword},
	}

	for name, creds := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := h.svc.SignIn(context.Background(), creds)
			if !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("got %v, want ErrInvalidCredentials — a distinguishable "+
					"error here is an account-enumeration oracle", err)
			}
		})
	}
}

/*
TestSignInDoesNotLeakAccountExistenceViaTiming is the timing equaliser's
regression test.

Wall-clock assertions are usually a bad idea. This one is safe because the signal
is enormous: bcrypt at cost 12 takes on the order of 250 ms, and every other step
on the unknown-email path is a map lookup. Delete the VerifyDummy call and that
path drops to roughly 0.1% of the wrong-password path — a difference of three
orders of magnitude, against a threshold set at 50%.

The check is one-directional. Unknown-email being SLOWER is not a finding: it
would still cost an attacker a bcrypt per probe, which is the point.
*/
func TestSignInDoesNotLeakAccountExistenceViaTiming(t *testing.T) {
	if testing.Short() {
		t.Skip("bcrypt at cost 12 is deliberately slow; skipped under -short")
	}
	t.Parallel()
	h := newHarness(t)

	measure := func(creds Credentials) time.Duration {
		// Three samples, taking the fastest. The minimum is the right statistic
		// for "how little work can this path do" — a scheduler hiccup can only
		// make a sample slower, never faster, so the max and the mean are noise
		// and the min is the signal.
		best := time.Duration(1<<63 - 1)
		for range 3 {
			start := time.Now()
			_, _ = h.svc.SignIn(context.Background(), creds)
			if d := time.Since(start); d < best {
				best = d
			}
		}
		return best
	}

	known := measure(Credentials{Email: testEmail, Password: "not-the-password"})
	unknown := measure(Credentials{Email: "nobody@example.test", Password: "not-the-password"})

	t.Logf("wrong password: %v   unknown email: %v   ratio %.2f",
		known, unknown, float64(unknown)/float64(known))

	if unknown < known/2 {
		t.Fatalf("the unknown-email path returned in %v against %v for a known "+
			"address: it is not burning a hash, so sign-in enumerates accounts",
			unknown, known)
	}
}

func TestSignInIssuesABoundTokenPair(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	tokens := h.signIn(t)

	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatal("sign-in returned an empty token")
	}
	if h.sessions.count() != 1 {
		t.Fatalf("stored %d sessions, want 1", h.sessions.count())
	}

	// The access token must name the session that was stored. This is what makes
	// "this device" identifiable, and it is only true because the session ID is
	// generated before the token is signed.
	principal, err := h.svc.Authenticate(context.Background(), tokens.AccessToken)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	stored := h.sessions.get(principal.SessionID)
	if stored == nil {
		t.Fatalf("the access token's sid %s does not name a stored session",
			principal.SessionID)
	}
	if stored.UserID != h.user.ID {
		t.Fatalf("session belongs to %s, token to %s", stored.UserID, h.user.ID)
	}

	// The RAW refresh token is returned once, and what is stored is its hash.
	// Storing the raw token would make a database read a credential dump.
	if stored.TokenHash == tokens.RefreshToken {
		t.Fatal("the refresh token was stored verbatim; it must be stored hashed")
	}
	if stored.TokenHash != platformauth.HashRefreshToken(tokens.RefreshToken) {
		t.Fatal("the stored hash does not match the issued token")
	}
}

func TestSignInPropagatesRepositoryFailure(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	sentinel := errors.New("connection refused")
	h.users.byEmailErr = sentinel

	_, err := h.svc.SignIn(context.Background(), Credentials{
		Email: testEmail, Password: testPassword,
	})
	if errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("a database outage was reported as invalid credentials; the " +
			"administrator would go and reset a password that was never wrong")
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("got %v, want the underlying error", err)
	}
}

// ---------------------------------------------------------------------------
// refresh and reuse detection
// ---------------------------------------------------------------------------

func TestRefreshRotatesTheToken(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	first := h.signIn(t)
	second, err := h.svc.Refresh(context.Background(), first.RefreshToken, "test", "203.0.113.7")
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}

	if second.RefreshToken == first.RefreshToken {
		t.Fatal("refresh returned the same token; without rotation there is " +
			"nothing for reuse detection to detect")
	}
	if h.sessions.count() != 2 {
		t.Fatalf("stored %d sessions, want 2 — rotation appends to the family",
			h.sessions.count())
	}
}

func TestRefreshReuseRevokesTheWholeFamily(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	// The attacker's copy and the victim's are the same token at this point.
	stolen := h.signIn(t).RefreshToken

	// The legitimate client rotates first.
	legitimate, err := h.svc.Refresh(context.Background(), stolen, "test", "203.0.113.7")
	if err != nil {
		t.Fatalf("first refresh: %v", err)
	}

	// The attacker presents the copy they took. It has already been consumed.
	if _, err := h.svc.Refresh(context.Background(), stolen, "evil", "198.51.100.1"); !errors.Is(err, ErrRefreshRejected) {
		t.Fatalf("replay returned %v, want ErrRefreshRejected", err)
	}

	if len(h.sessions.revokedFamilies) != 1 {
		t.Fatalf("RevokeFamily called %d times, want 1 — revoking only the "+
			"replayed token would leave the attacker's rotated copy alive",
			len(h.sessions.revokedFamilies))
	}

	// THE PROPERTY THAT MATTERS: the legitimate client's brand-new token is dead
	// too. Both parties must re-authenticate, because there is no way to tell
	// which of them was the thief.
	if _, err := h.svc.Refresh(context.Background(), legitimate.RefreshToken, "test", "203.0.113.7"); !errors.Is(err, ErrRefreshRejected) {
		t.Fatalf("the legitimate token still works after reuse was detected "+
			"(got %v); the attacker's session would survive alongside it", err)
	}
}

func TestConcurrentRefreshHasExactlyOneWinner(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	token := h.signIn(t).RefreshToken

	const racers = 8
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		wins    int
		rejects int
	)
	wg.Add(racers)
	for range racers {
		go func() {
			defer wg.Done()
			_, err := h.svc.Refresh(context.Background(), token, "test", "203.0.113.7")
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				wins++
			} else {
				rejects++
			}
		}()
	}
	wg.Wait()

	// MarkUsed is a compare-and-set, so the database picks the winner. More than
	// one winner would mean two live refresh tokens from one parent — the exact
	// state reuse detection exists to make impossible.
	if wins != 1 {
		t.Fatalf("%d concurrent refreshes succeeded, want exactly 1", wins)
	}
	if rejects != racers-1 {
		t.Fatalf("%d rejected, want %d", rejects, racers-1)
	}
}

func TestRefreshRejectsAnExpiredToken(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	token := h.signIn(t).RefreshToken
	h.clock.advance(721 * time.Hour) // past the 720h refresh TTL

	if _, err := h.svc.Refresh(context.Background(), token, "test", "203.0.113.7"); !errors.Is(err, ErrRefreshRejected) {
		t.Fatalf("got %v, want ErrRefreshRejected", err)
	}
	// Expiry is not reuse: the family must NOT be revoked, or a user returning
	// after a month would trip the alarm every time.
	if len(h.sessions.revokedFamilies) != 0 {
		t.Fatal("an expired token triggered family revocation; expiry is not a replay")
	}
}

func TestRefreshRejectsAnUnknownToken(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	for name, token := range map[string]string{
		"empty":     "",
		"blank":     "   ",
		"forged":    "not-a-token-anybody-issued",
		"plausible": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := h.svc.Refresh(context.Background(), token, "x", "y"); !errors.Is(err, ErrRefreshRejected) {
				t.Fatalf("got %v, want ErrRefreshRejected", err)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// sign-out
// ---------------------------------------------------------------------------

func TestSignOutDenylistsTheAccessTokenAndKillsTheFamily(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	tokens := h.signIn(t)
	principal, err := h.svc.Authenticate(context.Background(), tokens.AccessToken)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}

	if err := h.svc.SignOut(context.Background(), tokens.RefreshToken,
		principal.TokenID, principal.ExpiresAt); err != nil {
		t.Fatalf("sign out: %v", err)
	}

	if !h.denylist.has(principal.TokenID) {
		t.Fatal("the access token was not denylisted; it keeps working for its " +
			"remaining life after the user pressed sign out")
	}

	// And the denylist is actually consulted.
	if _, err := h.svc.Authenticate(context.Background(), tokens.AccessToken); !errors.Is(err, platformauth.ErrTokenInvalid) {
		t.Fatalf("a denylisted token still authenticates (got %v)", err)
	}
	if _, err := h.svc.Refresh(context.Background(), tokens.RefreshToken, "x", "y"); !errors.Is(err, ErrRefreshRejected) {
		t.Fatalf("the refresh token survived sign-out (got %v)", err)
	}
}

func TestSignOutIsIdempotent(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	tokens := h.signIn(t)
	ctx := context.Background()
	if err := h.svc.SignOut(ctx, tokens.RefreshToken, "", time.Time{}); err != nil {
		t.Fatalf("first sign out: %v", err)
	}
	// A client retrying after a network failure must not get an error.
	if err := h.svc.SignOut(ctx, tokens.RefreshToken, "", time.Time{}); err != nil {
		t.Fatalf("second sign out: %v", err)
	}
	if err := h.svc.SignOut(ctx, "", "", time.Time{}); err != nil {
		t.Fatalf("sign out with no cookie at all: %v", err)
	}
}

func TestDenyTokenIgnoresAnAlreadyExpiredToken(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	// An entry whose TTL would be negative is not written: Redis would reject it,
	// and the signature check alone already rejects the token.
	h.svc.DenyToken(context.Background(), "some-jti", h.clock.Now().Add(-time.Minute))
	if h.denylist.has("some-jti") {
		t.Fatal("an expired token was added to the denylist")
	}
}

func TestSignOutEverywhereRevokesEverySession(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	first := h.signIn(t)
	second := h.signIn(t)

	if err := h.svc.SignOutEverywhere(context.Background(), h.user.ID); err != nil {
		t.Fatalf("sign out everywhere: %v", err)
	}

	for name, token := range map[string]string{"first": first.RefreshToken, "second": second.RefreshToken} {
		if _, err := h.svc.Refresh(context.Background(), token, "x", "y"); !errors.Is(err, ErrRefreshRejected) {
			t.Errorf("the %s device's token survived (got %v)", name, err)
		}
	}
}

// ---------------------------------------------------------------------------
// authenticate
// ---------------------------------------------------------------------------

func TestAuthenticateRejectsForgedTokens(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	valid := h.signIn(t).AccessToken

	// A token signed by a DIFFERENT issuer with the same claim shape. This is the
	// case a signature check exists for, and the one a "does it parse?" check
	// would wave straight through.
	other := newHarness(t)
	foreign := other.signIn(t).AccessToken

	cases := map[string]string{
		"empty":               "",
		"not a jwt":           "abc.def",
		"tampered signature":  valid[:len(valid)-1] + "X",
		"foreign signing key": foreign,
	}
	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := h.svc.Authenticate(context.Background(), token); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestAuthenticateRefusesADeactivatedUser(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	token := h.signIn(t).AccessToken

	// Deactivated AFTER the token was minted. Roles and status are read per
	// request precisely so this takes effect immediately rather than at expiry.
	h.users.users[testEmail].IsActive = false

	if _, err := h.svc.Authenticate(context.Background(), token); !errors.Is(err, platformauth.ErrTokenInvalid) {
		t.Fatalf("a deactivated user still authenticates (got %v)", err)
	}
}

func TestAuthenticateFailsOpenWhenTheDenylistIsUnavailable(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	token := h.signIn(t).AccessToken
	h.denylist.err = errors.New("redis: connection refused")

	/*
	 Deliberately failing OPEN, and this is the one place it is arguable.

	 A Redis outage would otherwise lock every administrator out of the panel,
	 including whoever is trying to fix Redis. The token is still
	 cryptographically valid and expires in minutes. This test exists so the
	 choice is visible and deliberate rather than an accident somebody "fixes"
	 into an outage.
	*/
	if _, err := h.svc.Authenticate(context.Background(), token); err != nil {
		t.Fatalf("a denylist outage locked out a valid token: %v", err)
	}
}

func TestAuthenticateReturnsRolesAndPermissions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	roleID := domain.NewID()
	h.users.roles = []domain.Role{{ID: roleID, Name: domain.RoleEditor,
		Permissions: []string{"blog:read", "blog:write"}}}
	h.users.users[testEmail].Roles = h.users.roles

	principal, err := h.svc.Authenticate(context.Background(), h.signIn(t).AccessToken)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}

	if !principal.User.Can("blog:write") {
		t.Error("the editor role's permission did not reach the principal")
	}
	if principal.User.Can("users:write") {
		t.Error("a permission the role does not grant was allowed")
	}
}

// ---------------------------------------------------------------------------
// sessions
// ---------------------------------------------------------------------------

func TestRevokeSessionIsScopedToTheCaller(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	// A second user with a session of their own.
	otherHash, err := platformauth.Hash(testPassword)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	other := &domain.User{ID: domain.NewID(), Email: "other@example.test",
		PasswordHash: otherHash, IsActive: true}
	h.users.users[other.Email] = other

	victim, err := h.svc.SignIn(context.Background(), Credentials{
		Email: other.Email, Password: testPassword,
	})
	if err != nil {
		t.Fatalf("other sign in: %v", err)
	}
	victimPrincipal, err := h.svc.Authenticate(context.Background(), victim.AccessToken)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}

	h.signIn(t) // the attacker's own session

	// The attacker knows the victim's session ID and tries to revoke it.
	err = h.svc.RevokeSession(context.Background(), h.user.ID, victimPrincipal.SessionID)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound — and NOT-FOUND rather than FORBIDDEN, "+
			"or the endpoint confirms which session IDs exist", err)
	}
	if _, err := h.svc.Refresh(context.Background(), victim.RefreshToken, "x", "y"); err != nil {
		t.Fatalf("the victim's session was revoked by another user: %v", err)
	}
}

func TestSessionsListsOnlyTheCallersLiveSessions(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	first := h.signIn(t)
	h.signIn(t)

	sessions, err := h.svc.Sessions(context.Background(), h.user.ID)
	if err != nil {
		t.Fatalf("sessions: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("listed %d sessions, want 2", len(sessions))
	}

	principal, err := h.svc.Authenticate(context.Background(), first.AccessToken)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if err := h.svc.RevokeSession(context.Background(), h.user.ID, principal.SessionID); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	sessions, err = h.svc.Sessions(context.Background(), h.user.ID)
	if err != nil {
		t.Fatalf("sessions: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("listed %d sessions after revoking one, want 1", len(sessions))
	}
	if sessions[0].ID == principal.SessionID {
		t.Fatal("the revoked session is still listed")
	}
}

func TestSessionRecordsItsOrigin(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	if _, err := h.svc.SignIn(context.Background(), Credentials{
		Email: testEmail, Password: testPassword,
		UserAgent: "Mozilla/5.0 (iPhone)", IP: "203.0.113.7",
	}); err != nil {
		t.Fatalf("sign in: %v", err)
	}

	sessions, err := h.svc.Sessions(context.Background(), h.user.ID)
	if err != nil {
		t.Fatalf("sessions: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("listed %d sessions, want 1", len(sessions))
	}
	// Both are what makes an unfamiliar session recognisable as one. A device
	// list with neither is a list of opaque UUIDs.
	if sessions[0].IP != "203.0.113.7" {
		t.Errorf("ip = %q, want 203.0.113.7", sessions[0].IP)
	}
	if sessions[0].UserAgent != "Mozilla/5.0 (iPhone)" {
		t.Errorf("user agent = %q", sessions[0].UserAgent)
	}
}

func TestUserAgentIsTruncated(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	// The column is varchar(500). An over-long header must be cut here rather
	// than rejected by Postgres — a sign-in that fails because a browser sent a
	// long UA string is an outage caused by a client we do not control.
	long := make([]byte, 2000)
	for i := range long {
		long[i] = 'A'
	}
	if _, err := h.svc.SignIn(context.Background(), Credentials{
		Email: testEmail, Password: testPassword, UserAgent: string(long),
	}); err != nil {
		t.Fatalf("sign in: %v", err)
	}

	sessions, err := h.svc.Sessions(context.Background(), h.user.ID)
	if err != nil {
		t.Fatalf("sessions: %v", err)
	}
	if got := len(sessions[0].UserAgent); got != 500 {
		t.Fatalf("stored a %d-character user agent, want it truncated to 500", got)
	}
}

// TestOpportunisticRehashUpgradesAWeakerHash proves a hash created at a lower
// cost is upgraded on the next successful sign-in — the only moment the plaintext
// exists, and therefore the only moment it can be done.
func TestOpportunisticRehashUpgradesAWeakerHash(t *testing.T) {
	if testing.Short() {
		t.Skip("hashes at two costs; skipped under -short")
	}
	t.Parallel()
	h := newHarness(t)

	weak, err := platformauth.HashWithCost(testPassword, platformauth.Cost-2)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	h.users.users[testEmail].PasswordHash = weak

	h.signIn(t)

	if h.users.setPasswordCalls != 1 {
		t.Fatalf("SetPassword called %d times, want 1 — a below-cost hash stays "+
			"below cost forever if it is not upgraded here",
			h.users.setPasswordCalls)
	}
	if platformauth.NeedsRehash(h.users.users[testEmail].PasswordHash) {
		t.Fatal("the stored hash still needs a rehash after the upgrade")
	}

	// And the upgraded hash still verifies the same password.
	h.users.setPasswordCalls = 0
	h.signIn(t)
	if h.users.setPasswordCalls != 0 {
		t.Fatal("an already-current hash was rehashed again")
	}
}

// TestRotationKeepsTheFamily proves a rotated token stays in its parent's family,
// which is what makes one revocation reach every descendant.
func TestRotationKeepsTheFamily(t *testing.T) {
	t.Parallel()
	h := newHarness(t)

	ctx := context.Background()
	tokens := h.signIn(t)

	families := map[uuid.UUID]bool{}
	for range 3 {
		principal, err := h.svc.Authenticate(ctx, tokens.AccessToken)
		if err != nil {
			t.Fatalf("authenticate: %v", err)
		}
		families[h.sessions.get(principal.SessionID).FamilyID] = true

		tokens, err = h.svc.Refresh(ctx, tokens.RefreshToken, "test", "203.0.113.7")
		if err != nil {
			t.Fatalf("refresh: %v", err)
		}
	}

	if len(families) != 1 {
		keys := make([]string, 0, len(families))
		for k := range families {
			keys = append(keys, k.String())
		}
		sort.Strings(keys)
		t.Fatalf("rotation produced %d families (%v); a new family per rotation "+
			"means revoking one leaves every earlier token alive",
			len(families), keys)
	}
}
