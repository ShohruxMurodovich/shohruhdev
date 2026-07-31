// Command api is the shohruhdev.uz HTTP service.
//
//	@title			shohruhdev.uz API
//	@version		1.0
//	@description	Personal developer platform API — portfolio, blog, playground and admin CMS.
//	@BasePath		/api/v1
//
//	@securityDefinitions.apikey	BearerAuth
//	@in							header
//	@name						Authorization
//	@description				JWT access token. Obtain one from POST /auth/login.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/container"
	transporthttp "github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/handler"
)

// poolMetricsInterval is how often database pool stats are sampled.
const poolMetricsInterval = 15 * time.Second

func main() {
	// -healthcheck lets the container image probe itself without shipping curl
	// or wget. That keeps the final image distroless: no shell, no package
	// manager, nothing for an attacker who gets code execution to pivot with.
	healthcheck := flag.Bool("healthcheck", false, "probe the local health endpoint and exit")
	flag.Parse()

	if *healthcheck {
		os.Exit(runHealthcheck())
	}

	if err := run(); err != nil {
		// slog may not be configured yet if config loading failed, so write
		// plainly to stderr. A config error must be readable in `docker logs`
		// even when the logger never got built.
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// NotifyContext cancels on SIGINT/SIGTERM. Docker sends SIGTERM on `stop`
	// and on a rolling deploy, so this is the normal shutdown path, not an edge
	// case.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	c, err := container.New(ctx, cfg)
	if err != nil {
		return err
	}

	log := c.Logger

	health := handler.NewHealth(c.SQL, c.Cache, c.Clock, cfg.App.Version, string(cfg.App.Env))

	// The media origin is the browser-facing MinIO URL, not the internal endpoint.
	// Object URLs are rendered into HTML, so they have to be reachable from the
	// visitor's browser — `minio:9000` resolves only inside the compose network.
	mediaBaseURL := cfg.Storage.PublicURL

	srv := transporthttp.NewServer(transporthttp.Deps{
		Config:  cfg,
		Logger:  log,
		Metrics: c.Metrics,
		Cache:   c.Cache,
		Health:  health,
		Project: handler.NewProject(c.Services.Projects, mediaBaseURL),
		Profile: handler.NewProfile(c.Services.Profile, c.Clock, mediaBaseURL),
		Contact: handler.NewContact(c.Services.Contact, log),
		GitHub:  handler.NewGitHub(c.Services.GitHub),
	})

	// Sample pool stats on a ticker.
	metricsDone := make(chan struct{})
	go func() {
		defer close(metricsDone)
		t := time.NewTicker(poolMetricsInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				c.UpdatePoolMetrics()
			}
		}
	}()

	// Serve in a goroutine so main can select on either a signal or a listen
	// failure. Without this, a port already in use would block forever instead
	// of exiting with a useful error.
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Start() }()

	select {
	case err := <-serveErr:
		if err != nil {
			_ = c.Close(context.WithoutCancel(ctx))
			return fmt.Errorf("http server: %w", err)
		}
	case <-ctx.Done():
		log.Info("shutdown signal received", slog.Duration("grace", cfg.App.ShutdownTimeout))
	}

	// The shutdown context is deliberately derived from Background, not from
	// ctx: ctx is already cancelled by the signal, so a child of it would be
	// born expired and every cleanup step would abort immediately.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.App.ShutdownTimeout)
	defer cancel()

	var errs []error

	// Stop accepting connections and drain in-flight requests first, so nothing
	// is still trying to use the database when the pool closes.
	if err := srv.Shutdown(shutdownCtx); err != nil {
		errs = append(errs, fmt.Errorf("shutdown http: %w", err))
	}

	<-metricsDone

	if err := c.Close(shutdownCtx); err != nil {
		errs = append(errs, err)
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}

	log.Info("shutdown complete")
	return nil
}

// runHealthcheck probes the local health endpoint. Used by the Docker HEALTHCHECK.
func runHealthcheck() int {
	port := os.Getenv("API_PORT")
	if port == "" {
		port = "8080"
	}

	// Always probe the loopback interface, never API_HOST: the bind address may
	// be 0.0.0.0, which is not a valid destination to connect to.
	url := "http://" + net.JoinHostPort("127.0.0.1", port) + "/api/v1/health"

	// Context-bound rather than client.Get: the deadline then covers DNS, dial,
	// and the response body, not just the round trip. A probe that hangs is a
	// probe Docker reports as unhealthy for the wrong reason.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
		return 1
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
		return 1
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthcheck: status %d\n", resp.StatusCode)
		return 1
	}
	return 0
}
