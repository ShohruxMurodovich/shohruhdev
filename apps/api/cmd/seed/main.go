// Command seed loads the site's real content into the database.
//
// Idempotent: safe to run against an empty, partially seeded, or fully seeded
// database. Every write is an upsert on a natural key.
//
//	make seed
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/container"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/seed"
)

// runTimeout bounds the whole run. A seed is a few dozen small writes; if it has not
// finished in a minute, something is wrong and hanging a CI job is not the answer.
const runTimeout = time.Minute

func main() {
	// -check validates the seed data without touching the database, so CI can catch
	// a malformed entry without needing Postgres.
	checkOnly := flag.Bool("check", false, "validate the seed data and exit without writing")
	flag.Parse()

	if err := run(*checkOnly); err != nil {
		fmt.Fprintf(os.Stderr, "seed failed: %v\n", err)
		os.Exit(1)
	}
}

func run(checkOnly bool) error {
	// Validation first, before opening a connection. A malformed entry should fail
	// in milliseconds with a message naming the entry, not after writing half the
	// content and hitting a CHECK constraint.
	if err := seed.Validate(); err != nil {
		return fmt.Errorf("seed data is invalid: %w", err)
	}
	if checkOnly {
		fmt.Printf("seed data is valid: %d projects, %d experiences, %d skill groups, %d settings\n",
			len(seed.Projects), len(seed.Experiences), len(seed.SkillGroups), len(seed.Settings))
		return nil
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()

	c, err := container.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		// WithoutCancel so teardown still runs after a timeout or Ctrl-C — a
		// cancelled context would abort the connection close and leak the pool.
		if err := c.Close(context.WithoutCancel(ctx)); err != nil {
			c.Logger.Error("teardown failed", slog.String("error", err.Error()))
		}
	}()

	runner := seed.NewRunner(
		c.Repos.Projects,
		c.Repos.Profile,
		c.Repos.Taxonomy,
		c.Repos.Settings,
		c.Logger,
	)

	start := time.Now()
	res, err := runner.Run(ctx)
	if err != nil {
		return err
	}

	c.Logger.Info("seed complete",
		slog.Duration("took", time.Since(start)),
		slog.Int("categories", res.Categories),
		slog.Int("skill_groups", res.SkillGroups),
		slog.Int("skills", res.Skills),
		slog.Int("experiences", res.Experiences),
		slog.Int("education", res.Education),
		slog.Int("languages", res.Languages),
		slog.Int("social_links", res.SocialLinks),
		slog.Int("timeline", res.Timeline),
		slog.Int("projects", res.Projects),
		slog.Int("settings", res.Settings),
	)
	return nil
}
