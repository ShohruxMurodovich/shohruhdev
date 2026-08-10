// Package cached is the read-through cache helper every use case shares.
//
// It exists so the cache-aside sequence — build key, look up, load on miss, store,
// return — is written once. Repeated inline, that sequence is where the same three
// bugs keep appearing: a key built without the epoch, an error path that stores a
// zero value, and a cache outage that turns into a 500.
package cached

import (
	"context"
	"log/slog"
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/obs"
)

// Cache resource families. One epoch per family, so publishing a project
// invalidates every project-shaped key with a single INCR and leaves the profile
// and GitHub caches untouched.
const (
	ResourceProjects = "projects"
	ResourceProfile  = "profile"
	ResourceSettings = "settings"
	ResourceGitHub   = "github"
	ResourceStats    = "stats"
	ResourceBlog     = "blog"
	// ResourceComments is separate from ResourceBlog even though a comment count
	// appears on a post. Approving a comment would otherwise invalidate every
	// cached listing, every filter combination and every article body — the entire
	// blog cache — to update one number.
	ResourceComments = "comments"
)

// Default TTLs. These are the backstop, not the invalidation mechanism: content
// changes bump the epoch and take effect immediately, and the TTL only bounds how
// long an orphaned key occupies memory.
const (
	TTLContent  = 5 * time.Minute
	TTLProfile  = 15 * time.Minute
	TTLSettings = 15 * time.Minute
	TTLStats    = time.Minute
	TTLGitHub   = 6 * time.Hour
)

// Fetch returns a cached value, loading and storing it on a miss.
//
// Every cache failure is non-fatal. A Redis outage degrades this to a direct
// Postgres read, which is slower and entirely correct; propagating the error
// instead would make the cache a hard dependency and take the site down to protect
// a performance optimisation.
//
// The loader's error is always returned as-is, and nothing is stored on failure —
// caching a zero value after a transient database error would serve an empty
// projects list for the whole TTL.
func Fetch[T any](
	ctx context.Context,
	c domain.Cache,
	log *slog.Logger,
	resource, suffix string,
	ttl time.Duration,
	load func(context.Context) (T, error),
) (T, error) {
	var zero T

	if c == nil {
		return load(ctx)
	}
	log = obs.LoggerFor(ctx, log)

	key, err := c.Key(ctx, resource, suffix)
	if err != nil {
		log.Warn("cache key unavailable, reading through",
			slog.String("resource", resource),
			slog.String("error", err.Error()))
		return load(ctx)
	}

	var hit T
	found, err := c.Get(ctx, key, &hit)
	switch {
	case err != nil:
		log.Warn("cache read failed, reading through",
			slog.String("key", key),
			slog.String("error", err.Error()))
	case found:
		return hit, nil
	}

	value, err := load(ctx)
	if err != nil {
		return zero, err
	}

	if err := c.Set(ctx, key, value, ttl); err != nil {
		// The value is already loaded and correct; failing to memoise it costs a
		// repeat query, not correctness.
		log.Warn("cache write failed",
			slog.String("key", key),
			slog.String("error", err.Error()))
	}
	return value, nil
}

// Invalidate bumps a family's epoch, orphaning every key under it.
//
// Non-fatal by the same argument as Fetch, with one difference worth stating: a
// failed invalidation means stale reads until the TTL expires. That is why TTLs
// here are minutes rather than hours — the TTL is the recovery bound for exactly
// this case.
func Invalidate(ctx context.Context, c domain.Cache, log *slog.Logger, resources ...string) {
	if c == nil {
		return
	}
	log = obs.LoggerFor(ctx, log)

	for _, resource := range resources {
		if err := c.BumpEpoch(ctx, resource); err != nil {
			log.Error("cache invalidation failed; stale reads until TTL expiry",
				slog.String("resource", resource),
				slog.String("error", err.Error()))
		}
	}
}
