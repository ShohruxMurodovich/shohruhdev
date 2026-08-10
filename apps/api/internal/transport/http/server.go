// Package http wires the Fiber application: config, middleware chain, routes and
// graceful shutdown.
package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/compress"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/recover"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/obs"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/handler"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/middleware"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
)

// Server owns the Fiber app and its lifecycle.
type Server struct {
	app     *fiber.App
	cfg     *config.Config
	log     *slog.Logger
	metrics *obs.Metrics
}

// Deps is everything the HTTP layer needs from the container. Passed as a struct
// rather than a long parameter list so adding a dependency does not churn every
// call site, and so the wiring reads as a list of names at the point of use.
type Deps struct {
	Config  *config.Config
	Logger  *slog.Logger
	Metrics *obs.Metrics

	// Cache backs the rate limiter. Nil is a supported state — the limiter then
	// passes every request through rather than refusing to start.
	Cache domain.Cache

	Health handlerHealth
	Auth   *handler.Auth
	// AuthService backs the RequireAuth middleware. Narrowed to one method, so
	// the middleware can identify a caller and nothing else.
	AuthService middleware.AuthService
	Project     *handler.Project
	Blog        *handler.Blog
	Comment     *handler.Comment
	Profile     *handler.Profile
	Contact     *handler.Contact
	GitHub      *handler.GitHub

	// Admin handlers. Grouped rather than one per resource: they share a
	// permission model and a lifecycle, and forty fields here would obscure the
	// public surface above.
	AdminContent *handler.AdminContent
	AdminProfile *handler.AdminProfile
	AdminMedia   *handler.AdminMedia
	AdminSystem  *handler.AdminSystem
}

// handlerHealth is the minimal interface the router needs from the health handler,
// declared here so this package does not import handler and create an import
// cycle once handler starts needing response helpers.
type handlerHealth interface {
	Live(c fiber.Ctx) error
	Ready(c fiber.Ctx) error
}

// NewServer builds the Fiber app with the full middleware chain.
func NewServer(d Deps) *Server {
	cfg := d.Config

	app := fiber.New(fiber.Config{
		AppName: cfg.App.Name,

		// Every error — returned or panicked — funnels through one mapper, so a
		// handler can never accidentally invent its own error shape.
		ErrorHandler: response.ErrorHandler,

		ReadTimeout:  cfg.App.ReadTimeout,
		WriteTimeout: cfg.App.WriteTimeout,
		BodyLimit:    cfg.App.BodyLimit,

		// Trust the proxy's forwarded headers only when we are actually behind
		// one. Enabled while directly exposed, a client can set
		// X-Forwarded-For freely and defeat every per-IP rate limit, plus make
		// each analytics visitor hash whatever it likes.
		//
		// TrustProxy alone is not enough — it must be paired with a proxy
		// allowlist. With TrustProxy true and an empty TrustProxyConfig, Fiber
		// trusts the forwarded header from *any* source, which is the same hole
		// as not checking at all. nginx reaches the API over the compose bridge,
		// so trusting private and loopback ranges is exactly the right scope.
		TrustProxy: cfg.App.TrustProxy,
		TrustProxyConfig: fiber.TrustProxyConfig{
			Loopback: true,
			Private:  true,
		},

		// ProxyHeader is deliberately LEFT UNSET.
		//
		// Setting it makes Ctx.IP() return that header's value with no fallback, so
		// a request without the header gets an empty IP — see the long comment in
		// middleware/clientip.go. Client-address resolution happens in
		// middleware.ResolveClientIP instead, which walks CF-Connecting-IP →
		// X-Forwarded-For → socket peer and can never return empty.
		ProxyHeader: "",

		// Reject malformed values in forwarded headers rather than passing them
		// through to become log fields and Redis keys.
		EnableIPValidation: true,

		// The API is JSON-only; no template engine, no static files. Both are
		// the web app's job.
		DisableDefaultDate: false,
		StrictRouting:      false,
		CaseSensitive:      true,
	})

	// ---- middleware, in deliberate order ----

	// Recover first, so a panic in any later middleware is still converted into
	// a 500 rather than killing the process.
	app.Use(recover.New(recover.Config{
		EnableStackTrace: !cfg.App.Env.IsProduction(),
	}))

	// Request ID and logger next, so everything after this point is traceable.
	app.Use(middleware.RequestContext(d.Logger, cfg.App.TrustProxy))

	// Client address, resolved once. Before the access log, so every log line
	// carries the real address rather than an empty field.
	app.Use(middleware.ResolveClientIP(cfg.App.TrustProxy))
	app.Use(middleware.Metrics(d.Metrics))
	app.Use(middleware.AccessLog(d.Logger))

	// Security headers.
	app.Use(helmet.New(helmet.Config{
		// The API returns JSON, never HTML, so the strictest possible CSP is
		// correct here: nothing should ever be loaded from an API response.
		ContentSecurityPolicy: "default-src 'none'; frame-ancestors 'none'",
		// nosniff matters even for JSON: without it, a browser may sniff a
		// crafted response body as HTML and execute it.
		XSSProtection:      "0",
		ContentTypeNosniff: "nosniff",
		XFrameOptions:      "DENY",
		ReferrerPolicy:     "strict-origin-when-cross-origin",
		// HSTS is meaningful only over TLS, and setting it in development would
		// pin localhost to https in the browser's HSTS store — which is
		// genuinely annoying to undo.
		//
		// Note the inverted field name: helmet exposes HSTSExcludeSubdomains,
		// so leaving it false is what *includes* subdomains.
		HSTSMaxAge:            hstsMaxAge(cfg.App.Env.IsProduction()),
		HSTSExcludeSubdomains: false,
		// Preload is opt-in and effectively irreversible — the browser-vendor
		// list is slow to remove from. Not worth it for an apex that may want a
		// plain-HTTP subdomain later.
		HSTSPreloadEnabled: false,
	}))

	app.Use(cors.New(cors.Config{
		AllowOrigins: cfg.CORS.Origins,
		AllowMethods: []string{
			fiber.MethodGet, fiber.MethodPost, fiber.MethodPut,
			fiber.MethodPatch, fiber.MethodDelete, fiber.MethodOptions,
		},
		AllowHeaders: []string{
			fiber.HeaderOrigin, fiber.HeaderContentType, fiber.HeaderAccept,
			fiber.HeaderAuthorization, fiber.HeaderXRequestID, "Idempotency-Key",
		},
		ExposeHeaders: []string{
			fiber.HeaderXRequestID,
			"X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset",
		},
		// Required for the refresh-token cookie to be sent at all.
		AllowCredentials: true,
		MaxAge:           int((12 * time.Hour).Seconds()),
	}))

	// Compression last in the chain, so it wraps handler output.
	//
	// Streaming routes must bypass this — a compressor buffers to build a block,
	// which turns an SSE stream into one lump delivered at the end. The Next
	// predicate excludes them rather than relying on remembering to mount
	// compression per-route.
	app.Use(compress.New(compress.Config{
		Level: compress.LevelBestSpeed,
		Next:  isStreamingRoute,
	}))

	s := &Server{app: app, cfg: cfg, log: d.Logger, metrics: d.Metrics}
	s.registerRoutes(d)
	return s
}

/*
Validate refuses a Deps with a handler missing.

── WHY THIS EXISTS ──

A nil handler pointer is not a compile error and not a registration error. Go
evaluates `d.Auth.SignIn` as a method VALUE on a nil pointer perfectly happily,
so the route registers, the server starts, every probe passes — and the first
request to that endpoint panics on a nil receiver and returns a 500 with no
indication of the cause.

That is exactly how this was found: an admin handler was left unwired, the API
booted clean, and the failure surfaced as "invalid memory address" in a stack
trace three layers deep. Checking at construction turns a mystery 500 in
production into a named failure at boot, where it belongs.
*/
func (d Deps) Validate() error {
	required := []struct {
		name    string
		missing bool
	}{
		{"Config", d.Config == nil},
		{"Logger", d.Logger == nil},
		{"Metrics", d.Metrics == nil},
		{"Health", d.Health == nil},
		{"Auth", d.Auth == nil},
		{"AuthService", d.AuthService == nil},
		{"Project", d.Project == nil},
		{"Blog", d.Blog == nil},
		{"Comment", d.Comment == nil},
		{"Profile", d.Profile == nil},
		{"Contact", d.Contact == nil},
		{"GitHub", d.GitHub == nil},
		{"AdminContent", d.AdminContent == nil},
		{"AdminProfile", d.AdminProfile == nil},
		{"AdminMedia", d.AdminMedia == nil},
		{"AdminSystem", d.AdminSystem == nil},
	}

	var missing []string
	for _, dep := range required {
		if dep.missing {
			missing = append(missing, dep.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("http: these dependencies were not wired: %s",
			strings.Join(missing, ", "))
	}

	// Cache is deliberately absent from the list. Nil is a SUPPORTED state — the
	// rate limiter passes requests through rather than refusing to start — and
	// listing it here would turn a documented degradation into a boot failure.
	return nil
}

// isStreamingRoute reports whether compression must be skipped.
//
// Any route that streams incrementally — SSE, WebSocket upgrade — is excluded.
// Compression is one of three independent places a stream can be silently
// buffered; the other two are nginx proxy_buffering and Cloudflare's 524 timeout,
// both handled in the nginx config.
func isStreamingRoute(c fiber.Ctx) bool {
	p := c.Path()
	return hasPrefix(p, "/api/v1/ws") ||
		hasPrefix(p, "/api/v1/analytics/live") ||
		c.Get(fiber.HeaderAccept) == "text/event-stream"
}

func hasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

func hstsMaxAge(production bool) int {
	if production {
		return int((365 * 24 * time.Hour).Seconds())
	}
	return 0
}

// App exposes the Fiber app, for tests that want to drive it in-process.
func (s *Server) App() *fiber.App { return s.app }

// Start begins listening. Blocks until the server stops.
func (s *Server) Start() error {
	s.log.Info("http server listening",
		slog.String("addr", s.cfg.App.Addr()),
		slog.String("env", string(s.cfg.App.Env)),
		slog.String("version", s.cfg.App.Version),
	)

	err := s.app.Listen(s.cfg.App.Addr(), fiber.ListenConfig{
		DisableStartupMessage: true,
		EnablePrefork:         false,
	})
	// A closed server during shutdown is the expected path, not a failure.
	if err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

// Shutdown drains in-flight requests, then stops.
//
// Bounded by the caller's context: draining forever is not graceful, it is a hung
// deploy. When the deadline passes, remaining connections are dropped — which is
// the right trade, because the alternative is a rollout that never completes.
func (s *Server) Shutdown(ctx context.Context) error {
	s.log.Info("http server shutting down")
	return s.app.ShutdownWithContext(ctx)
}
