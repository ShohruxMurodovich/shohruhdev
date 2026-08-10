package http

import (
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/middleware"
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

	// ---- global rate limit ----
	//
	// Mounted on /api/v1 rather than at the root, so a Prometheus scrape can never
	// be throttled by visitor traffic. Registered after health for the same reason:
	// a liveness probe that gets a 429 will be interpreted as a dead container and
	// the orchestrator will restart a perfectly healthy service.
	if s.cfg.RateLimit.Enabled {
		v1.Use(middleware.RateLimit(d.Cache, s.log, middleware.RateLimitConfig{
			Name:   "global",
			Max:    s.cfg.RateLimit.Max,
			Window: s.cfg.RateLimit.Window,
		}))
	}

	// ---- authentication ----
	//
	// Sign-in gets the strictest bucket on the service. It is the one endpoint
	// where a successful guess is worth something, so the limit is about
	// credential stuffing rather than about load — and it is per-IP, on top of
	// the global limit, because a stuffing run is many attempts from few sources.
	auth := v1.Group("/auth")

	signInChain := []any{}
	if s.cfg.RateLimit.Enabled {
		signInChain = append(signInChain, middleware.RateLimit(d.Cache, s.log,
			middleware.RateLimitConfig{
				Name:   "signin",
				Max:    s.cfg.RateLimit.AuthMax,
				Window: s.cfg.RateLimit.Window,
			}))
	}
	signInChain = append(signInChain, d.Auth.SignIn)
	auth.Post("/sign-in", signInChain[0], signInChain[1:]...)

	// Refresh is NOT behind RequireAuth: its whole purpose is to run when the
	// access token has expired. It authenticates with the refresh cookie instead.
	auth.Post("/refresh", d.Auth.Refresh)

	// Sign-out IS behind RequireAuth, so the access token's JTI can be
	// denylisted. Without a verified token there is no JTI to revoke, and the
	// token would keep working for the rest of its life.
	authed := auth.Group("", middleware.RequireAuth(d.AuthService, s.log))
	authed.Post("/sign-out", d.Auth.SignOut)
	authed.Post("/sign-out-everywhere", d.Auth.SignOutEverywhere)
	authed.Get("/me", d.Auth.Me)
	authed.Get("/sessions", d.Auth.Sessions)
	authed.Delete("/sessions/:id", d.Auth.RevokeSession)

	// ---- projects ----
	//
	// The static segments are registered BEFORE /:slug. Fiber matches in
	// registration order, so a /:slug registered first would swallow /featured and
	// /filters as if they were project slugs — and the failure is a confusing 404
	// for a route that visibly exists.
	projects := v1.Group("/projects")
	projects.Get("/", d.Project.List)
	projects.Get("/featured", d.Project.Featured)
	projects.Get("/slugs", d.Project.Slugs)
	projects.Get("/filters", d.Project.Filters)
	projects.Get("/:slug", d.Project.BySlug)

	// ---- blog ----
	//
	// Static segments before /:slug, for the same reason as projects: Fiber matches
	// in registration order, so a /:slug registered first would swallow /featured
	// and /slugs as though they were post slugs.
	//
	// The nested routes under /:slug are registered before the bare /:slug so the
	// grouping reads in one block; ordering does not matter between them because
	// their paths have different depths.
	posts := v1.Group("/posts")
	posts.Get("/", d.Blog.List)
	posts.Get("/featured", d.Blog.Featured)
	posts.Get("/latest", d.Blog.Latest)
	posts.Get("/slugs", d.Blog.Slugs)
	posts.Get("/filters", d.Blog.Filters)
	posts.Get("/:slug/related", d.Blog.Related)
	posts.Get("/:slug/comments", d.Comment.Thread)

	// Comment submission gets the contact form's stricter bucket rather than the
	// global one: it is the second unauthenticated write on the public site, and
	// the one an automated spam run will find first.
	//
	// The argument order matters. Fiber v3's Add does
	// `append([]any{handler}, handlers...)`, so the FIRST argument runs first and
	// the variadic ones run after it. A limiter passed in the variadic position
	// sits downstream of a handler that never calls c.Next(), which leaves the
	// endpoint unprotected while looking protected.
	commentChain := []any{}
	if s.cfg.RateLimit.Enabled {
		commentChain = append(commentChain, middleware.RateLimit(d.Cache, s.log,
			middleware.RateLimitConfig{
				Name:   "comment",
				Max:    s.cfg.RateLimit.ContactMax,
				Window: s.cfg.RateLimit.ContactWindow,
			}))
	}
	commentChain = append(commentChain, d.Comment.Submit)
	posts.Post("/:slug/comments", commentChain[0], commentChain[1:]...)

	posts.Get("/:slug", d.Blog.BySlug)

	// ---- profile ----
	v1.Get("/profile", d.Profile.Full)
	v1.Get("/stats", d.Profile.Stats)
	v1.Get("/settings", d.Profile.Settings)

	// ---- github activity ----
	v1.Get("/github/activity", d.GitHub.Activity)

	// ---- contact ----
	//
	// Its own much stricter bucket, on top of the global one. A contact form is the
	// only unauthenticated write on the public site, so it is the only endpoint
	// where abuse costs something real — a full inbox and an SMTP bill.
	//
	// Note the argument order. Fiber v3's Add() does
	// `append([]any{handler}, handlers...)`, so the FIRST argument runs first and the
	// variadic ones run after it. Passing the limiter in the variadic position —
	// `Post(path, handler, limiter)` — registers it downstream of a handler that
	// never calls c.Next(), so it is unreachable and the endpoint is unprotected
	// while looking protected. The limiter goes first; the handler goes last.
	//
	// The parameter type is []any rather than []fiber.Handler, because the same
	// variadic accepts route-scoped config as well as handlers.
	contactChain := []any{}
	if s.cfg.RateLimit.Enabled {
		contactChain = append(contactChain, middleware.RateLimit(d.Cache, s.log,
			middleware.RateLimitConfig{
				Name:   "contact",
				Max:    s.cfg.RateLimit.ContactMax,
				Window: s.cfg.RateLimit.ContactWindow,
			}))
	}
	contactChain = append(contactChain, d.Contact.Submit)
	v1.Post("/contact", contactChain[0], contactChain[1:]...)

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
