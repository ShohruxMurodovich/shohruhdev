// Package db owns the database connection and pool configuration.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
)

// Open connects to Postgres and configures the pool.
//
// Verifies connectivity before returning. Failing at boot with a clear message is
// far better than the first request failing with a connection error thirty seconds
// after a deploy that looked successful.
func Open(ctx context.Context, cfg config.Postgres, log *slog.Logger, debug bool) (*gorm.DB, error) {
	gormCfg := &gorm.Config{
		Logger: newGormLogger(log, debug),

		// GORM's default is to wrap every single write in its own transaction.
		// That doubles the round trips for no benefit here, because anything
		// genuinely multi-statement goes through the UnitOfWork port explicitly.
		SkipDefaultTransaction: true,

		// The domain owns naming; GORM's pluralisation guesses are not worth
		// arguing with, so table names are set explicitly on each model.
		DisableForeignKeyConstraintWhenMigrating: true,

		// Timestamps come from the database (DEFAULT now() plus a trigger), not
		// from the application clock. Two writers with different clock skew
		// must not produce inconsistent ordering, and raw-SQL migrations bypass
		// GORM's hooks entirely.
		NowFunc: func() time.Time { return time.Now().UTC() },
	}

	gdb, err := gorm.Open(postgres.Open(cfg.DSN()), gormCfg)
	if err != nil {
		return nil, fmt.Errorf("open postgres (%s): %w", cfg.RedactedDSN(), err)
	}

	pool, err := gdb.DB()
	if err != nil {
		return nil, fmt.Errorf("access sql pool: %w", err)
	}

	pool.SetMaxOpenConns(cfg.MaxOpenConns)
	pool.SetMaxIdleConns(cfg.MaxIdleConns)
	// A lifetime cap matters behind a connection-terminating proxy or a
	// failover: a connection pinned open forever will eventually be a stale
	// handle to a server that has moved.
	pool.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	pool.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.PingContext(pingCtx); err != nil {
		return nil, fmt.Errorf("ping postgres (%s): %w", cfg.RedactedDSN(), err)
	}

	log.Info("postgres connected",
		slog.String("host", cfg.Host),
		slog.Int("port", cfg.Port),
		slog.String("database", cfg.Database),
		slog.String("sslmode", cfg.SSLMode),
		slog.Int("max_open_conns", cfg.MaxOpenConns),
	)
	return gdb, nil
}

// SQL returns the underlying *sql.DB, for health checks and pool stats.
func SQL(gdb *gorm.DB) (*sql.DB, error) { return gdb.DB() }

// Close shuts the pool down.
func Close(gdb *gorm.DB) error {
	pool, err := gdb.DB()
	if err != nil {
		return err
	}
	return pool.Close()
}

// newGormLogger bridges GORM's logger onto slog.
//
// GORM's default logger writes to stdout in its own format, which means half the
// service's output is structured JSON and half is not — and Loki can only parse
// one of those.
func newGormLogger(log *slog.Logger, debug bool) gormlogger.Interface {
	level := gormlogger.Warn
	if debug {
		level = gormlogger.Info
	}
	return gormlogger.New(slogWriter{log: log}, gormlogger.Config{
		SlowThreshold: 200 * time.Millisecond,
		LogLevel:      level,
		// Missing rows are an expected outcome that use cases translate into
		// domain.ErrNotFound. Logging each one as an error would fill the log
		// with noise from every 404.
		IgnoreRecordNotFoundError: true,
		ParameterizedQueries:      !debug,
		Colorful:                  false,
	})
}

type slogWriter struct{ log *slog.Logger }

func (w slogWriter) Printf(format string, args ...any) {
	w.log.Info("gorm", slog.String("message", fmt.Sprintf(format, args...)))
}
