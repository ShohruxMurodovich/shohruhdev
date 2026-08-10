// Package container is the dependency-injection graph.
//
// Manual constructor wiring, not wire or fx. For a service this size the generated
// indirection buys nothing, and it costs the two things that actually matter here:
// construction order is readable top to bottom, and — more importantly — shutdown
// order is explicit. Graceful drain requires the HTTP server to stop before the
// database pool closes, and getting that right is much easier to see and review as
// a plain function than as generated code.
package container

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"gorm.io/gorm"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/cache"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/db"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/platform/obs"
)

// Container holds every constructed dependency.
type Container struct {
	Config  *config.Config
	Logger  *slog.Logger
	Metrics *obs.Metrics
	Clock   domain.Clock

	GORM  *gorm.DB
	SQL   *sql.DB
	Cache *cache.Cache

	Adapters *Adapters
	Repos    *Repos
	Services *Services

	// Tracer shutdown, registered when OTel is enabled.
	shutdownTracer func(context.Context) error

	// closers run in reverse registration order on Close, mirroring defer.
	closers []namedCloser
}

type namedCloser struct {
	name  string
	close func() error
}

// New constructs the container, wiring infrastructure in dependency order.
//
// On any failure it tears down whatever was already built before returning. Without
// that, a Redis failure after Postgres connected would leak the pool — and in a
// crash-loop that leak repeats every few seconds until the database refuses new
// connections, turning a clear config error into an opaque outage.
func New(ctx context.Context, cfg *config.Config) (c *Container, err error) {
	logger := obs.NewLogger(cfg.Log.Level, cfg.Log.Format)
	// Set the default so any package that logs without a context still produces
	// output in the configured format.
	slog.SetDefault(logger)

	c = &Container{
		Config:  cfg,
		Logger:  logger,
		Metrics: obs.NewMetrics("shohruhdev"),
		Clock:   domain.SystemClock{},
	}

	defer func() {
		if err != nil {
			// Best-effort teardown; the original error is what the caller needs.
			_ = c.Close(context.WithoutCancel(ctx))
		}
	}()

	if err = c.initTracing(ctx); err != nil {
		return nil, err
	}
	if err = c.initDatabase(ctx); err != nil {
		return nil, err
	}
	if err = c.initCache(ctx); err != nil {
		return nil, err
	}

	// Infrastructure is up; everything below is pure construction and cannot fail.
	// Ordered so each layer only sees what already exists: adapters, then
	// repositories, then the use cases that compose both.
	c.initAdapters()
	c.initRepos()
	if err := c.initServices(); err != nil {
		// A failure here is a misconfiguration — a JWT secret too short to secure
		// HS256, for instance — and it must stop the boot. A service that starts
		// with an unsafe signing key is worse than one that refuses to start.
		return nil, err
	}

	logger.Info("container ready",
		slog.String("env", string(cfg.App.Env)),
		slog.String("version", cfg.App.Version),
		slog.Bool("otel", cfg.OTel.Enabled),
		slog.Bool("github_stats", cfg.GitHub.Enabled()),
		slog.Bool("smtp", cfg.SMTP.Enabled()),
		slog.Bool("oauth_github", cfg.OAuth.GitHubEnabled()),
		slog.Bool("oauth_google", cfg.OAuth.GoogleEnabled()),
	)
	return c, nil
}

func (c *Container) initTracing(ctx context.Context) error {
	if !c.Config.OTel.Enabled {
		c.Logger.Debug("tracing disabled")
		return nil
	}

	shutdown, err := obs.InitTracing(ctx, obs.TracingOptions{
		ServiceName:    c.Config.OTel.ServiceName,
		ServiceVersion: c.Config.App.Version,
		Environment:    string(c.Config.App.Env),
		Endpoint:       c.Config.OTel.Endpoint,
		SampleRatio:    c.Config.OTel.SampleRatio,
	})
	if err != nil {
		// Tracing is observability, not function. A collector that is down must
		// not stop the service from serving traffic — that would make the
		// monitoring stack a hard dependency of the thing it monitors.
		c.Logger.Warn("tracing unavailable, continuing without it",
			slog.String("endpoint", c.Config.OTel.Endpoint),
			slog.String("error", err.Error()))
		return nil
	}

	c.shutdownTracer = shutdown
	c.Logger.Info("tracing enabled",
		slog.String("endpoint", c.Config.OTel.Endpoint),
		slog.Float64("sample_ratio", c.Config.OTel.SampleRatio))
	return nil
}

func (c *Container) initDatabase(ctx context.Context) error {
	gdb, err := db.Open(ctx, c.Config.Postgres, c.Logger, c.Config.Log.Level == "debug")
	if err != nil {
		return err
	}
	c.GORM = gdb

	pool, err := db.SQL(gdb)
	if err != nil {
		return err
	}
	c.SQL = pool

	c.register("postgres", func() error { return db.Close(gdb) })
	return nil
}

func (c *Container) initCache(ctx context.Context) error {
	rc, err := cache.New(ctx, c.Config.Redis, c.Logger, c.Metrics)
	if err != nil {
		return err
	}
	c.Cache = rc
	c.register("redis", rc.Close)
	return nil
}

// register adds a closer, run in reverse order on Close.
func (c *Container) register(name string, fn func() error) {
	c.closers = append(c.closers, namedCloser{name: name, close: fn})
}

// Close releases every dependency in reverse construction order.
//
// Reverse order matters: a dependency built later may hold a reference to one built
// earlier, so closing forwards can mean using an already-closed handle.
//
// Every closer runs even if an earlier one fails; the errors are joined. Bailing on
// the first failure would leak everything after it, which is the opposite of what a
// cleanup path should do.
func (c *Container) Close(ctx context.Context) error {
	var errs []error

	// Tracer first: it flushes buffered spans, and those spans describe work
	// done against the resources about to close.
	if c.shutdownTracer != nil {
		if err := c.shutdownTracer(ctx); err != nil {
			errs = append(errs, fmt.Errorf("shutdown tracer: %w", err))
		}
		c.shutdownTracer = nil
	}

	for i := len(c.closers) - 1; i >= 0; i-- {
		cl := c.closers[i]
		if err := cl.close(); err != nil {
			errs = append(errs, fmt.Errorf("close %s: %w", cl.name, err))
			continue
		}
		c.Logger.Debug("closed", slog.String("dependency", cl.name))
	}
	c.closers = nil

	return errors.Join(errs...)
}

// UpdatePoolMetrics samples database pool stats into Prometheus.
//
// Called on a ticker rather than per request: pool stats are a point-in-time
// snapshot, and sampling them thousands of times a second would cost more than the
// information is worth.
func (c *Container) UpdatePoolMetrics() {
	if c.SQL == nil {
		return
	}
	stats := c.SQL.Stats()
	c.Metrics.DBConnsOpen.Set(float64(stats.OpenConnections))
	c.Metrics.DBConnsIdle.Set(float64(stats.Idle))
}
