// Package cache implements the domain.Cache port on Redis.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/obs"
)

// epochTTL bounds how long an epoch counter lives.
//
// Long, but not infinite. If a resource is never written for a year the counter
// can expire and reset to 0, which at worst serves one stale entry per key —
// versus keeping a key alive forever for a resource nobody touches.
const epochTTL = 30 * 24 * time.Hour

// Cache implements domain.Cache.
//
// Invalidation is epoch-based, and there is deliberately no DeletePattern method.
// A SCAN-and-delete sweep is O(keyspace), blocks progressively as the keyspace
// grows, and is racy: a key written between the scan and the delete survives it.
// Incrementing an epoch orphans an entire key family in one atomic operation and
// lets TTL reclaim the memory in the background.
type Cache struct {
	rdb     *redis.Client
	prefix  string
	log     *slog.Logger
	metrics *obs.Metrics
}

// New connects to Redis and verifies reachability.
func New(ctx context.Context, cfg config.Redis, log *slog.Logger, m *obs.Metrics) (*Cache, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr(),
		Password: cfg.Password,
		DB:       cfg.DB,

		// Short timeouts: this is a cache. If Redis is slow, the correct
		// behaviour is to miss and hit Postgres, not to make every request wait.
		DialTimeout:  3 * time.Second,
		ReadTimeout:  time.Second,
		WriteTimeout: time.Second,

		PoolSize:     10,
		MinIdleConns: 2,
		MaxRetries:   2,
	})

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		return nil, fmt.Errorf("ping redis (%s db=%d): %w", cfg.Addr(), cfg.DB, err)
	}

	log.Info("redis connected",
		slog.String("addr", cfg.Addr()),
		slog.Int("db", cfg.DB),
		slog.String("prefix", cfg.Prefix),
	)

	return &Cache{rdb: rdb, prefix: cfg.Prefix, log: log, metrics: m}, nil
}

// Client exposes the raw client, for the denylist and rate limiter which need
// Redis primitives the Cache port does not model.
func (c *Cache) Client() *redis.Client { return c.rdb }

// Key builds a namespaced key including the resource's current epoch, so bumping
// the epoch renders every previously-written key unreachable.
func (c *Cache) Key(ctx context.Context, resource, suffix string) (string, error) {
	epoch, err := c.Epoch(ctx, resource)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s:v%d:%s:%s", c.prefix, epoch, resource, suffix), nil
}

// Get reads and JSON-decodes a value.
//
// A cache miss is (false, nil) — not an error. Callers branch on found, and a
// missing key is the single most common outcome of a cache lookup.
func (c *Cache) Get(ctx context.Context, key string, dst any) (bool, error) {
	raw, err := c.rdb.Get(ctx, key).Bytes()
	switch {
	case errors.Is(err, redis.Nil):
		c.metrics.CacheOps.WithLabelValues("get", "miss").Inc()
		return false, nil
	case err != nil:
		c.metrics.CacheOps.WithLabelValues("get", "error").Inc()
		// Deliberately not wrapped as fatal by callers: a cache failure must
		// degrade to a database read, never to a failed request.
		return false, fmt.Errorf("cache get %q: %w", key, err)
	}

	if err := json.Unmarshal(raw, dst); err != nil {
		// A value that will not decode is poison — most likely a struct shape
		// that changed across a deploy. Drop it rather than returning an error
		// forever, so the next read repopulates it correctly.
		c.metrics.CacheOps.WithLabelValues("get", "error").Inc()
		_ = c.rdb.Del(ctx, key).Err()
		obs.L(ctx).Warn("evicted undecodable cache entry",
			slog.String("key", key), slog.String("error", err.Error()))
		return false, nil
	}

	c.metrics.CacheOps.WithLabelValues("get", "hit").Inc()
	return true, nil
}

// Set JSON-encodes and stores a value.
func (c *Cache) Set(ctx context.Context, key string, val any, ttl time.Duration) error {
	raw, err := json.Marshal(val)
	if err != nil {
		return fmt.Errorf("cache marshal %q: %w", key, err)
	}
	if err := c.rdb.Set(ctx, key, raw, ttl).Err(); err != nil {
		c.metrics.CacheOps.WithLabelValues("set", "error").Inc()
		return fmt.Errorf("cache set %q: %w", key, err)
	}
	c.metrics.CacheOps.WithLabelValues("set", "success").Inc()
	return nil
}

// Delete removes specific keys.
func (c *Cache) Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	if err := c.rdb.Del(ctx, keys...).Err(); err != nil {
		c.metrics.CacheOps.WithLabelValues("delete", "error").Inc()
		return fmt.Errorf("cache delete: %w", err)
	}
	c.metrics.CacheOps.WithLabelValues("delete", "success").Inc()
	return nil
}

// Epoch returns the current epoch for a resource family, initialising it to 1 when
// absent.
func (c *Cache) Epoch(ctx context.Context, resource string) (int64, error) {
	key := c.epochKey(resource)

	val, err := c.rdb.Get(ctx, key).Result()
	switch {
	case errors.Is(err, redis.Nil):
		// SetNX rather than Set: two concurrent initialisers must not clobber
		// each other, or one of them writes cache entries against an epoch the
		// other has already replaced.
		if err := c.rdb.SetNX(ctx, key, 1, epochTTL).Err(); err != nil {
			return 0, fmt.Errorf("init epoch %q: %w", resource, err)
		}
		return 1, nil
	case err != nil:
		return 0, fmt.Errorf("read epoch %q: %w", resource, err)
	}

	n, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		// Corrupted counter: reset rather than fail every cached read from here
		// on. Worst case is one round of cold reads.
		if err := c.rdb.Set(ctx, key, 1, epochTTL).Err(); err != nil {
			return 0, fmt.Errorf("reset epoch %q: %w", resource, err)
		}
		return 1, nil
	}
	return n, nil
}

// BumpEpoch invalidates every cached key for a resource family with one INCR.
func (c *Cache) BumpEpoch(ctx context.Context, resource string) error {
	key := c.epochKey(resource)
	if err := c.rdb.Incr(ctx, key).Err(); err != nil {
		c.metrics.CacheOps.WithLabelValues("bump_epoch", "error").Inc()
		return fmt.Errorf("bump epoch %q: %w", resource, err)
	}
	// INCR on a missing key creates it without a TTL, so the expiry has to be
	// re-applied or the counter leaks a permanent key.
	_ = c.rdb.Expire(ctx, key, epochTTL).Err()

	c.metrics.CacheOps.WithLabelValues("bump_epoch", "success").Inc()
	obs.L(ctx).Debug("cache family invalidated", slog.String("resource", resource))
	return nil
}

// Incr increments a counter, applying the TTL on creation. Backs rate limiting and
// view counts.
func (c *Cache) Incr(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	// A pipeline so INCR and EXPIRE are one round trip. Without the EXPIRE, a
	// rate-limit key created by INCR would never expire and the caller would be
	// throttled forever.
	pipe := c.rdb.TxPipeline()
	incr := pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("incr %q: %w", key, err)
	}
	return incr.Val(), nil
}

// Ping backs the readiness probe.
func (c *Cache) Ping(ctx context.Context) error { return c.rdb.Ping(ctx).Err() }

// Close releases the connection pool.
func (c *Cache) Close() error { return c.rdb.Close() }

func (c *Cache) epochKey(resource string) string {
	return fmt.Sprintf("%s:epoch:%s", c.prefix, resource)
}

// Compile-time assertion that Cache satisfies the port. Catches a signature drift
// at build time rather than at wiring time.
var _ domain.Cache = (*Cache)(nil)
