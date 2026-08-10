package auth

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

/*
Hand-written fakes rather than generated mocks.

The auth tests assert behaviour — "the family was revoked", "a hash was computed
even though no user matched" — not call sequences, and a fake that records what
happened reads better for that than an expectation script. It also keeps this
package's tests runnable without a code-generation step, which matters for the one
suite most likely to be run in a hurry after touching security code.
*/

// fakeUsers is an in-memory UserRepository keyed by email.
type fakeUsers struct {
	mu    sync.Mutex
	users map[string]*domain.User
	roles []domain.Role

	// setPasswordCalls records opportunistic rehashes.
	setPasswordCalls int
	// touchCalls records last-login writes.
	touchCalls int
	// byEmailErr, when set, is returned instead of a lookup result — for the
	// "the database is down" path, which must NOT look like a bad password.
	byEmailErr error
}

func newFakeUsers(users ...*domain.User) *fakeUsers {
	f := &fakeUsers{users: make(map[string]*domain.User, len(users))}
	for _, u := range users {
		f.users[u.Email] = u
	}
	return f
}

func (f *fakeUsers) ByEmail(_ context.Context, email string) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.byEmailErr != nil {
		return nil, f.byEmailErr
	}
	u, ok := f.users[email]
	if !ok {
		return nil, domain.ErrNotFound
	}
	clone := *u
	return &clone, nil
}

func (f *fakeUsers) ByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.ID == id {
			clone := *u
			return &clone, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (f *fakeUsers) SetPassword(_ context.Context, id uuid.UUID, hash string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.setPasswordCalls++
	for _, u := range f.users {
		if u.ID == id {
			u.PasswordHash = hash
			return nil
		}
	}
	return domain.ErrNotFound
}

func (f *fakeUsers) TouchLastLogin(_ context.Context, id uuid.UUID, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.touchCalls++
	for _, u := range f.users {
		if u.ID == id {
			u.LastLoginAt = &at
			return nil
		}
	}
	return domain.ErrNotFound
}

func (f *fakeUsers) RoleByName(_ context.Context, name string) (*domain.Role, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range f.roles {
		if f.roles[i].Name == name {
			clone := f.roles[i]
			return &clone, nil
		}
	}
	return nil, domain.ErrNotFound
}

// The rest of the port. Unused by the auth use case, present so the fake
// satisfies the interface — which is itself worth having: if somebody widens the
// service's dependency on the repository, this file stops compiling and the new
// dependency has to be acknowledged rather than absorbed.
func (f *fakeUsers) Create(context.Context, *domain.User) error { return nil }
func (f *fakeUsers) Update(context.Context, *domain.User) error { return nil }
func (f *fakeUsers) SoftDelete(context.Context, uuid.UUID) error {
	return nil
}
func (f *fakeUsers) ByGitHubID(context.Context, string) (*domain.User, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeUsers) ByGoogleID(context.Context, string) (*domain.User, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeUsers) List(context.Context, domain.PageRequest) (domain.Page[domain.User], error) {
	return domain.Page[domain.User]{}, nil
}
func (f *fakeUsers) SetRoles(context.Context, uuid.UUID, []uuid.UUID) error { return nil }
func (f *fakeUsers) Roles(context.Context) ([]domain.Role, error)           { return f.roles, nil }
func (f *fakeUsers) CountAdmins(context.Context) (int64, error)             { return 1, nil }

// fakeSessions is an in-memory SessionRepository.
type fakeSessions struct {
	mu       sync.Mutex
	byID     map[uuid.UUID]*domain.Session
	byHash   map[string]uuid.UUID
	createRr error

	// revokedFamilies records every RevokeFamily call, which is how the reuse
	// tests prove the response was family-wide and not token-local.
	revokedFamilies []uuid.UUID
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{
		byID:   map[uuid.UUID]*domain.Session{},
		byHash: map[string]uuid.UUID{},
	}
}

func (f *fakeSessions) Create(_ context.Context, s *domain.Session) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createRr != nil {
		return f.createRr
	}
	if s.ID == uuid.Nil {
		s.ID = domain.NewID()
	}
	clone := *s
	f.byID[s.ID] = &clone
	f.byHash[s.TokenHash] = s.ID
	return nil
}

func (f *fakeSessions) ByTokenHash(_ context.Context, hash string) (*domain.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.byHash[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	clone := *f.byID[id]
	return &clone, nil
}

// MarkUsed is a compare-and-set, exactly as the Postgres implementation is: it
// affects a row only while used_at is null. A fake that unconditionally succeeded
// would make the concurrent-refresh test pass without testing anything.
func (f *fakeSessions) MarkUsed(_ context.Context, id uuid.UUID, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.byID[id]
	if !ok || s.UsedAt != nil || s.RevokedAt != nil {
		return domain.ErrNotFound
	}
	s.UsedAt = &at
	return nil
}

func (f *fakeSessions) Revoke(_ context.Context, id uuid.UUID, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.byID[id]
	if !ok {
		return domain.ErrNotFound
	}
	s.RevokedAt = &at
	return nil
}

func (f *fakeSessions) RevokeFamily(_ context.Context, familyID uuid.UUID, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revokedFamilies = append(f.revokedFamilies, familyID)
	for _, s := range f.byID {
		if s.FamilyID == familyID && s.RevokedAt == nil {
			revoked := at
			s.RevokedAt = &revoked
		}
	}
	return nil
}

func (f *fakeSessions) RevokeAllForUser(_ context.Context, userID uuid.UUID, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.byID {
		if s.UserID == userID && s.RevokedAt == nil {
			revoked := at
			s.RevokedAt = &revoked
		}
	}
	return nil
}

func (f *fakeSessions) ActiveForUser(_ context.Context, userID uuid.UUID) ([]domain.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.Session
	for _, s := range f.byID {
		if s.UserID == userID && s.RevokedAt == nil {
			out = append(out, *s)
		}
	}
	return out, nil
}

func (f *fakeSessions) DeleteExpired(context.Context, time.Time) (int64, error) { return 0, nil }

// count returns how many sessions are stored, for assertions about rotation
// creating a new row rather than mutating the old one.
func (f *fakeSessions) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.byID)
}

// get returns a stored session by id.
func (f *fakeSessions) get(id uuid.UUID) *domain.Session {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.byID[id]
	if !ok {
		return nil
	}
	clone := *s
	return &clone
}

// fakeDenylist records denylisted JTIs.
type fakeDenylist struct {
	mu      sync.Mutex
	entries map[string]time.Duration
	// err, when set, is returned by Contains — the Redis-outage path, which the
	// service is designed to fail OPEN on.
	err error
}

func newFakeDenylist() *fakeDenylist {
	return &fakeDenylist{entries: map[string]time.Duration{}}
}

func (f *fakeDenylist) Add(_ context.Context, jti string, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries[jti] = ttl
	return nil
}

func (f *fakeDenylist) Contains(_ context.Context, jti string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return false, f.err
	}
	_, ok := f.entries[jti]
	return ok, nil
}

func (f *fakeDenylist) has(jti string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.entries[jti]
	return ok
}

// fixedClock is a Clock the test advances by hand, so expiry can be crossed
// without sleeping.
type fixedClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fixedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fixedClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}
