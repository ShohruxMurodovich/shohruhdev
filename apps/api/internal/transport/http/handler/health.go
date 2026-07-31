// Package handler holds the HTTP handlers.
package handler

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
)

// Health serves liveness and readiness probes.
//
// The distinction is not pedantry — it changes what an orchestrator does. Liveness
// answers "is this process wedged, should it be killed?" and must not depend on
// anything external, or a brief database blip triggers a restart loop that makes
// the outage worse. Readiness answers "can this instance serve traffic right now?"
// and must check dependencies, so a instance with a dead database is removed from
// rotation instead of returning errors.
type Health struct {
	db      *sql.DB
	cache   domain.Cache
	clock   domain.Clock
	version string
	env     string

	startedAt time.Time
}

// NewHealth builds the health handler.
func NewHealth(db *sql.DB, cache domain.Cache, clock domain.Clock, version, env string) *Health {
	return &Health{
		db:        db,
		cache:     cache,
		clock:     clock,
		version:   version,
		env:       env,
		startedAt: clock.Now(),
	}
}

// LiveResponse is the liveness payload.
type LiveResponse struct {
	Status        string `json:"status"`
	Version       string `json:"version"`
	Env           string `json:"env"`
	UptimeSeconds int64  `json:"uptime_seconds"`
}

// Live handles GET /api/v1/health.
//
// Deliberately checks nothing. If this handler runs, the process is alive and the
// HTTP stack works — which is precisely and only what liveness means.
func (h *Health) Live(c fiber.Ctx) error {
	return response.OK(c, LiveResponse{
		Status:        "ok",
		Version:       h.version,
		Env:           h.env,
		UptimeSeconds: int64(h.clock.Now().Sub(h.startedAt).Seconds()),
	})
}

// CheckResult is one dependency's status.
type CheckResult struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Latency string `json:"latency"`
	Error   string `json:"error,omitempty"`
}

// ReadyResponse is the readiness payload.
type ReadyResponse struct {
	Status string        `json:"status"`
	Checks []CheckResult `json:"checks"`
}

// readyCheckTimeout bounds each dependency check.
//
// Short on purpose. A readiness probe that hangs for thirty seconds is worse than
// one that fails fast: the orchestrator's own probe timeout fires first, the
// result is an ambiguous timeout rather than a clear failure, and meanwhile a
// goroutine and a database connection are pinned per probe.
const readyCheckTimeout = 2 * time.Second

// Ready handles GET /api/v1/health/ready.
//
// Checks run concurrently so total latency is the slowest check rather than their
// sum. With two dependencies that is a small win; it stops being small as
// dependencies accumulate, and getting the shape right now costs nothing.
func (h *Health) Ready(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), readyCheckTimeout)
	defer cancel()

	checks := make([]CheckResult, 2)
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		checks[0] = h.check(ctx, "postgres", func(ctx context.Context) error {
			if h.db == nil {
				return errNotConfigured
			}
			return h.db.PingContext(ctx)
		})
	}()

	go func() {
		defer wg.Done()
		checks[1] = h.check(ctx, "redis", func(ctx context.Context) error {
			if h.cache == nil {
				return errNotConfigured
			}
			return h.cache.Ping(ctx)
		})
	}()

	wg.Wait()

	status := "ok"
	httpStatus := fiber.StatusOK
	for _, ch := range checks {
		if ch.Status != "ok" {
			status = "degraded"
			// 503 is the correct signal: the process is fine, but it cannot
			// serve requests, so take it out of rotation rather than restart it.
			httpStatus = fiber.StatusServiceUnavailable
			break
		}
	}

	return c.Status(httpStatus).JSON(response.Envelope{
		Data: ReadyResponse{Status: status, Checks: checks},
	})
}

// errNotConfigured marks a dependency that was never wired up — distinct from one
// that is wired and failing.
var errNotConfigured = errNotConfiguredType{}

type errNotConfiguredType struct{}

func (errNotConfiguredType) Error() string { return "not configured" }

func (h *Health) check(ctx context.Context, name string, probe func(context.Context) error) CheckResult {
	start := time.Now()
	err := probe(ctx)
	res := CheckResult{
		Name:    name,
		Status:  "ok",
		Latency: time.Since(start).Round(time.Microsecond).String(),
	}
	if err != nil {
		res.Status = "error"
		// Safe to expose: readiness is not a public endpoint, and an operator
		// staring at a failing probe needs the actual reason.
		res.Error = err.Error()
	}
	return res
}
