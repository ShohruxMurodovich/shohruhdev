// Command migrate applies, rolls back and inspects database migrations.
//
// A separate binary from the API rather than a flag on it. Migrations run as their
// own compose service that must complete before the API starts, and mixing the two
// invites the failure mode where three API replicas race to migrate on deploy.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/migrations"
)

// embeddedDir is the path goose walks inside the embedded FS.
//
// The embed directive is `*.sql` in the migrations package, so the FS root holds
// the .sql files directly — there is no "migrations" subdirectory inside it.
// Passing "migrations" here yields "migrations directory does not exist", which
// reads like a missing folder rather than the path-root mismatch it actually is.
const embeddedDir = "."

// sourceDir is the real on-disk directory, used only by `create` — a new
// migration has to land in the source tree to be committed.
const sourceDir = "migrations"

const usage = `migrate — database migrations for shohruhdev.uz

Usage:
  migrate up                 Apply all pending migrations (default)
  migrate up-by-one          Apply the next pending migration only
  migrate down               Roll back the most recent migration
  migrate down-to VERSION    Roll back to a specific version
  migrate redo               Roll back and re-apply the most recent migration
  migrate status             Show which migrations have been applied
  migrate version            Show the current schema version
  migrate create NAME        Create a new timestamped migration file
  migrate validate           Verify every migration parses without applying it
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	command := "up"
	if len(args) > 0 {
		command = args[0]
	}

	switch command {
	case "-h", "--help", "help":
		fmt.Print(usage)
		return nil

	case "create":
		if len(args) < 2 {
			return errors.New("create requires a name, e.g. migrate create add_project_tags")
		}
		// Writes into the source tree, not the embedded FS — this is a
		// development command, and the new file has to be committed.
		return goose.Create(nil, sourceDir, args[1], "sql")

	case "validate":
		// Parses every migration without touching a database. Cheap CI gate that
		// catches an unterminated StatementBegin block before it reaches
		// production and leaves the schema half-applied.
		goose.SetBaseFS(migrations.FS)
		if err := goose.SetDialect("postgres"); err != nil {
			return err
		}
		if _, err := goose.CollectMigrations(embeddedDir, 0, goose.MaxVersion); err != nil {
			return fmt.Errorf("validate: %w", err)
		}
		fmt.Println("all migrations parse cleanly")
		return nil
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	db, err := openDB(cfg.Postgres)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return fmt.Errorf("set dialect: %w", err)
	}
	goose.SetLogger(goose.NopLogger())
	goose.SetTableName("schema_migrations")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	switch command {
	case "up":
		if err := goose.UpContext(ctx, db, embeddedDir); err != nil {
			return fmt.Errorf("up: %w", err)
		}
		return reportVersion(ctx, db)

	case "up-by-one":
		if err := goose.UpByOneContext(ctx, db, embeddedDir); err != nil {
			return fmt.Errorf("up-by-one: %w", err)
		}
		return reportVersion(ctx, db)

	case "down":
		// Guarded in production. Rolling back a migration that dropped a column
		// does not bring the data back, and a mistyped command against the live
		// database is not recoverable from a shell prompt.
		if cfg.App.Env.IsProduction() && os.Getenv("MIGRATE_ALLOW_DOWN") != "yes" {
			return errors.New("refusing to roll back in production; set MIGRATE_ALLOW_DOWN=yes to override")
		}
		if err := goose.DownContext(ctx, db, embeddedDir); err != nil {
			return fmt.Errorf("down: %w", err)
		}
		return reportVersion(ctx, db)

	case "down-to":
		if len(args) < 2 {
			return errors.New("down-to requires a version")
		}
		if cfg.App.Env.IsProduction() && os.Getenv("MIGRATE_ALLOW_DOWN") != "yes" {
			return errors.New("refusing to roll back in production; set MIGRATE_ALLOW_DOWN=yes to override")
		}
		var version int64
		if _, err := fmt.Sscanf(args[1], "%d", &version); err != nil {
			return fmt.Errorf("invalid version %q", args[1])
		}
		if err := goose.DownToContext(ctx, db, embeddedDir, version); err != nil {
			return fmt.Errorf("down-to: %w", err)
		}
		return reportVersion(ctx, db)

	case "redo":
		if err := goose.RedoContext(ctx, db, embeddedDir); err != nil {
			return fmt.Errorf("redo: %w", err)
		}
		return reportVersion(ctx, db)

	case "status":
		// goose exports NopLogger but not a constructor for its stdout logger,
		// so status supplies its own — otherwise the table it prints goes nowhere.
		goose.SetLogger(stdoutLogger{})
		return goose.StatusContext(ctx, db, embeddedDir)

	case "version":
		return reportVersion(ctx, db)

	default:
		fmt.Print(usage)
		return fmt.Errorf("unknown command %q", command)
	}
}

// stdoutLogger satisfies goose.Logger by writing to stdout.
//
// Fatalf deliberately does not exit. goose calls it on some failures, and having a
// library terminate the process robs main of the chance to close the database
// handle and return a proper exit status.
type stdoutLogger struct{}

func (stdoutLogger) Printf(format string, v ...any) { fmt.Printf(format, v...) }
func (stdoutLogger) Fatalf(format string, v ...any) { fmt.Fprintf(os.Stderr, format, v...) }

// openDB connects via pgx's database/sql driver.
//
// pgx rather than lib/pq: lib/pq is in maintenance mode, and pgx handles the
// partitioned-table and generated-column DDL in these migrations without the
// prepared-statement quirks that trip up the older driver.
func openDB(cfg config.Postgres) (*sql.DB, error) {
	db, err := sql.Open("pgx", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	// Single connection. goose takes an advisory lock for the whole run, so
	// extra connections would sit idle — and on a partitioned schema they can
	// deadlock against the DDL the migration itself is executing.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	// Retry the initial connection. The migrate service starts alongside
	// Postgres in compose, and even with a healthcheck gate the socket can
	// briefly refuse connections during startup.
	var lastErr error
	for attempt := 1; attempt <= 10; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		err := db.PingContext(ctx)
		cancel()
		if err == nil {
			return db, nil
		}
		lastErr = err
		fmt.Fprintf(os.Stderr, "waiting for postgres (attempt %d/10): %v\n", attempt, err)
		time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
	}

	_ = db.Close()
	return nil, fmt.Errorf("postgres unreachable at %s: %w", cfg.RedactedDSN(), lastErr)
}

func reportVersion(ctx context.Context, db *sql.DB) error {
	v, err := goose.GetDBVersionContext(ctx, db)
	if err != nil {
		return fmt.Errorf("read version: %w", err)
	}
	fmt.Printf("schema version: %d\n", v)
	return nil
}
