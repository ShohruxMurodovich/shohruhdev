// Package redis holds Redis-backed implementations of domain ports.
package redis

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// Denylist implements domain.Denylist over Redis.
//
// ── WHY REDIS AND NOT POSTGRES ──
//
// This is checked on EVERY authenticated request, so the read has to be cheap.
// It is also the only store here whose entries are supposed to disappear on
// their own: a denylisted token stops mattering the moment it would have expired
// anyway, and Redis's TTL does that for free. In Postgres it would be a table
// that grows with every sign-out plus a sweep job to keep it from growing
// forever.
//
// The trade is that a Redis flush loses the denylist. The use case accounts for
// that by failing open with an ERROR log — see auth.Service.Authenticate — on the
// reasoning that a Redis outage should not lock every administrator out of the
// panel, including whoever is trying to fix Redis.
type Denylist struct {
	rdb    *redis.Client
	prefix string
}

// NewDenylist constructs the denylist.
func NewDenylist(rdb *redis.Client) *Denylist {
	// Its own key prefix, outside the cache's epoch namespace. A denylist entry
	// must survive a cache invalidation — bumping an epoch to publish a blog post
	// must not un-revoke anybody's token.
	return &Denylist{rdb: rdb, prefix: "shdev:denylist:"}
}

var _ domain.Denylist = (*Denylist)(nil)

// Add denylists a token ID for the given duration.
func (d *Denylist) Add(ctx context.Context, jti string, ttl time.Duration) error {
	if jti == "" {
		return fmt.Errorf("redis: refusing to denylist an empty token id")
	}
	if ttl <= 0 {
		// Already expired, so there is nothing to revoke. Silently succeeding is
		// right: the caller's intent — "this token must not work" — already holds.
		return nil
	}

	// The value is a single byte. Only the KEY carries meaning, and storing
	// anything more would be data at rest for no reader.
	if err := d.rdb.Set(ctx, d.key(jti), 1, ttl).Err(); err != nil {
		return fmt.Errorf("redis: denylist add: %w", err)
	}
	return nil
}

// Contains reports whether a token ID has been revoked.
func (d *Denylist) Contains(ctx context.Context, jti string) (bool, error) {
	if jti == "" {
		// A token with no ID cannot be revoked and should never have been issued.
		// Reported as not-denylisted; the caller rejects it for other reasons.
		return false, nil
	}

	err := d.rdb.Get(ctx, d.key(jti)).Err()
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, redis.Nil):
		// The overwhelmingly common path: not revoked.
		return false, nil
	default:
		// A real failure — distinguished from "not present" so the caller can
		// decide what to do about an unavailable denylist rather than silently
		// treating an outage as "no tokens are revoked".
		return false, fmt.Errorf("redis: denylist check: %w", err)
	}
}

func (d *Denylist) key(jti string) string { return d.prefix + jti }
