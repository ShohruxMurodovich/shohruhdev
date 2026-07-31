package http

import (
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
)

// registerRoutes mounts every route.
//
// One function, so the entire URL surface is readable in one screen. Route
// registration scattered across handler constructors is how an API ends up with
// endpoints nobody remembers exposing.
func (s *Server) registerRoutes(d Deps) {
	// ---- operational endpoints, outside /api/v1 ----

	// Metrics is intentionally not under /api/v1: it is not part of the public
	// contract, it is not versioned, and in production the nginx config refuses
	// it from outside the internal network. Prometheus scrapes it directly over
	// the compose network.
	s.app.Get("/metrics", adaptor.HTTPHandler(
		promhttp.HandlerFor(s.metrics.Registry, promhttp.HandlerOpts{
			// Surface collector faults as 500 rather than serving a partial
			// scrape that looks like a metrics drop.
			ErrorHandling: promhttp.HTTPErrorOnError,
		}),
	))

	v1 := s.app.Group("/api/v1")

	// ---- health ----
	health := v1.Group("/health")
	health.Get("/", d.Health.Live)
	health.Get("/ready", d.Health.Ready)

	// ---- 404 ----
	//
	// A catch-all so an unknown path returns the standard error envelope rather
	// than Fiber's default HTML-ish body. A client parsing `error.code` should
	// never have to special-case "the router didn't match".
	//
	// Registered as All("/*") rather than Use(): a bare Use() mounts at "/", so
	// every 404 would be recorded under route="/" in the metrics — indistinguishable
	// from real homepage traffic. The explicit wildcard gives 404s their own
	// bounded label, which is both honest and still one series rather than one
	// per probed path.
	s.app.All("/*", func(c fiber.Ctx) error {
		return response.Fail(c, domain.ErrNotFound)
	})
}
