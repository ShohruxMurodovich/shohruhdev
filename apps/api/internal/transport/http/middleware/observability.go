// Package middleware holds the HTTP middleware chain.
package middleware

import (
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/obs"
)

// maxInboundRequestIDLen bounds an accepted upstream ID. Without a cap, a client
// can push an arbitrarily long string into every log line for the request.
const maxInboundRequestIDLen = 64

// RequestContext threads the request ID and a request-scoped logger through the
// context, so every downstream log line and database span is correlatable.
//
// It must run early — anything before it logs without a request ID.
//
// trustProxy controls whether an inbound X-Request-ID is honoured. Behind nginx
// that is desirable, because it makes one trace span the proxy hop. Directly
// exposed it is not: a caller could reuse one ID for every request and make log
// correlation useless, or inject newlines to forge log entries.
func RequestContext(base *slog.Logger, trustProxy bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		var id string
		if trustProxy {
			id = sanitiseRequestID(c.Get(fiber.HeaderXRequestID))
		}
		if id == "" {
			id = obs.NewRequestID()
		}

		ctx := obs.WithRequestID(c.Context(), id)
		logger := obs.LoggerFor(ctx, base)
		ctx = obs.WithLogger(ctx, logger)

		c.SetContext(ctx)
		c.Set(fiber.HeaderXRequestID, id)

		return c.Next()
	}
}

// AccessLog logs one line per completed request.
//
// Deliberately after the handler, so it can record the real status and duration.
// 5xx logs at error, 4xx at warn, everything else at info — a scanner probing for
// /wp-login.php should be visible but must not drown the signal.
func AccessLog(base *slog.Logger) fiber.Handler {
	return func(c fiber.Ctx) error {
		start := time.Now()
		err := c.Next()
		elapsed := time.Since(start)

		status := c.Response().StatusCode()
		log := obs.LoggerFor(c.Context(), base)

		attrs := []any{
			slog.String("method", c.Method()),
			slog.String("path", c.Path()),
			slog.String("route", routePattern(c)),
			slog.Int("status", status),
			slog.Duration("duration", elapsed),
			slog.String("ip", ClientIP(c)),
		}
		// User agent is useful for triage but long and noisy, so it is attached
		// only when something went wrong.
		if status >= 400 {
			attrs = append(attrs, slog.String("user_agent", c.Get(fiber.HeaderUserAgent)))
		}

		switch {
		case status >= 500:
			log.Error("request", attrs...)
		case status >= 400:
			log.Warn("request", attrs...)
		default:
			log.Info("request", attrs...)
		}
		return err
	}
}

// Metrics records request counts, latency, in-flight count and response size.
func Metrics(m *obs.Metrics) fiber.Handler {
	return func(c fiber.Ctx) error {
		m.HTTPInFlight.Inc()
		start := time.Now()

		err := c.Next()

		m.HTTPInFlight.Dec()

		route := routePattern(c)
		status := c.Response().StatusCode()

		m.HTTPRequests.WithLabelValues(
			c.Method(), route, obs.StatusClass(status),
		).Inc()

		m.HTTPDuration.WithLabelValues(c.Method(), route).
			Observe(time.Since(start).Seconds())

		if size := len(c.Response().Body()); size > 0 {
			m.HTTPResponseSize.WithLabelValues(route).Observe(float64(size))
		}

		return err
	}
}

// sanitiseRequestID accepts an upstream ID only if it is short and contains
// nothing but safe characters.
//
// The character filter is not cosmetic: an ID containing a newline, injected into
// a text-format log line, lets a caller forge additional log entries. Restricting
// to an alphanumeric-plus-separators set closes that, and rejecting rather than
// stripping means a malformed header produces a fresh ID instead of a mangled one.
func sanitiseRequestID(raw string) string {
	if raw == "" || len(raw) > maxInboundRequestIDLen {
		return ""
	}
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		switch {
		case ch >= 'a' && ch <= 'z',
			ch >= 'A' && ch <= 'Z',
			ch >= '0' && ch <= '9',
			ch == '-', ch == '_', ch == '.':
		default:
			return ""
		}
	}
	return raw
}

// routePattern returns the registered route pattern, e.g. `/api/v1/projects/:slug`.
//
// This is the single most important line in this file for operational safety.
// Using c.Path() here would create one time series per distinct URL — every blog
// slug, every project, every 404 probe from a scanner — and Prometheus memory
// grows with series count. Cardinality is what kills a TSDB, not traffic.
func routePattern(c fiber.Ctx) string {
	if r := c.Route(); r != nil && r.Path != "" {
		return r.Path
	}
	// Defensive only. The router registers a catch-all All("/*"), so in practice
	// every request — including a 404 — matches something and this branch is not
	// reached. It stays as a guard in case a future middleware short-circuits
	// before routing, where an empty label would silently group unrelated traffic.
	return "unmatched"
}
