package middleware

import (
	"log/slog"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/obs"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
)

// RateLimitConfig configures one bucket.
type RateLimitConfig struct {
	// Name distinguishes buckets in Redis, so the global limit and the contact
	// limit do not share a counter.
	Name   string
	Max    int
	Window time.Duration
}

// RateLimit returns a fixed-window rate limiter backed by Redis.
//
// Redis rather than Fiber's in-memory limiter, because an in-memory bucket is
// per-process: two API replicas would each allow the full quota, and a restart would
// hand an abuser a fresh allowance. This bucket survives both.
//
// Fixed window, not sliding. A fixed window allows a burst of up to 2×Max across a
// boundary, which for a personal site is an acceptable trade for one INCR per
// request — a sliding window needs a sorted set per client and several commands.
//
// Fails OPEN. If Redis is unreachable the request is allowed through, because the
// alternative is that a cache outage takes down the whole site to protect against
// abuse that may not be happening. The endpoints that matter have a second,
// database-backed check behind them.
func RateLimit(cache domain.Cache, log *slog.Logger, cfg RateLimitConfig) fiber.Handler {
	return func(c fiber.Ctx) error {
		if cache == nil {
			return c.Next()
		}

		ctx := c.Context()

		// ClientIP, not c.IP(): the latter returns "" whenever ProxyHeader is set
		// and the header is absent, which silently disables this whole limiter.
		ip := ClientIP(c)
		if ip == "" {
			// Should be unreachable — resolveIP terminates at the socket peer — but
			// bucketing every unidentified request together would let one client
			// exhaust the quota for all of them, so let it through instead.
			return c.Next()
		}

		// Window-stamped key, which is what makes this a fixed window: the key
		// changes when the window rolls, so the old counter simply expires.
		bucket := strconv.FormatInt(time.Now().UnixNano()/int64(cfg.Window), 10)
		key, err := cache.Key(ctx, "ratelimit:"+cfg.Name, ip+":"+bucket)
		if err != nil {
			obs.LoggerFor(ctx, log).Warn("rate limit key unavailable; allowing request",
				slog.String("bucket", cfg.Name),
				slog.String("error", err.Error()))
			return c.Next()
		}

		// Incr sets the TTL on creation. One round trip per request, and the TTL
		// means an abandoned bucket cleans itself up.
		count, err := cache.Incr(ctx, key, cfg.Window)
		if err != nil {
			obs.LoggerFor(ctx, log).Warn("rate limit check failed; allowing request",
				slog.String("bucket", cfg.Name),
				slog.String("error", err.Error()))
			return c.Next()
		}

		remaining := cfg.Max - int(count)
		if remaining < 0 {
			remaining = 0
		}
		c.Set("X-RateLimit-Limit", strconv.Itoa(cfg.Max))
		c.Set("X-RateLimit-Remaining", strconv.Itoa(remaining))

		if int(count) > cfg.Max {
			// Retry-After is the seconds left in the current window, so a
			// well-behaved client waits exactly as long as it needs to rather
			// than guessing.
			retryAfter := int(cfg.Window.Seconds()) -
				int(time.Now().Unix())%int(cfg.Window.Seconds())
			c.Set("Retry-After", strconv.Itoa(retryAfter))

			obs.LoggerFor(ctx, log).Warn("rate limit exceeded",
				slog.String("bucket", cfg.Name),
				slog.String("ip", ip),
				slog.String("route", routePattern(c)),
				slog.Int64("count", count),
				slog.Int("max", cfg.Max))

			return response.Fail(c, domain.ErrRateLimited)
		}

		return c.Next()
	}
}
