// Command seed loads the site's real content into the database.
//
// Idempotent: safe to run against an empty, partially seeded, or fully seeded
// database. Every write is an upsert on a natural key.
//
//	make seed
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/blogsync"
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
	blogDir := flag.String("blog-dir", blogsync.DefaultDir,
		"directory of .mdx articles to index; empty to skip the blog sync")
	flag.Parse()

	if err := run(*checkOnly, *blogDir); err != nil {
		fmt.Fprintf(os.Stderr, "seed failed: %v\n", err)
		os.Exit(1)
	}
}

func run(checkOnly bool, blogDir string) error {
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
		c.Repos.Blog,
		c.Repos.Profile,
		c.Repos.Taxonomy,
		c.Repos.Settings,
		c.Repos.Users,
		c.Logger,
	)

	start := time.Now()
	res, err := runner.Run(ctx)
	if err != nil {
		return err
	}

	// The MDX sync runs AFTER the seed, not before: articles reference blog
	// categories by slug, and those categories are created by the seed. Running it
	// first would fail every post whose frontmatter names a category, on a fresh
	// database, for a reason that has nothing to do with the article.
	//
	// A missing directory is a skip with a message, not a failure. The API image
	// does not carry the web app's content, so `make seed` inside a container is a
	// legitimate way to run this without any .mdx files present.
	articles, archived := 0, 0
	switch {
	case blogDir == "":
		c.Logger.Info("blog sync skipped (-blog-dir is empty)")
	case !blogsync.Exists(blogDir):
		c.Logger.Warn("blog sync skipped: content directory not found",
			slog.String("dir", blogDir),
			slog.String("hint", "run from apps/api, or pass -blog-dir"))
	default:
		syncRes, err := blogsync.NewSyncer(c.Repos.Blog, c.Repos.Taxonomy, c.Logger).
			Sync(ctx, blogDir)
		if err != nil {
			return fmt.Errorf("blog sync: %w", err)
		}
		articles, archived = syncRes.Indexed, syncRes.Archived
	}

	// The administrator is bootstrapped last, so its "you can now sign in" line is
	// the final thing on screen rather than scrolling away under the content
	// counts — and because a generated password is printed exactly once.
	admin, err := runner.SeedAdmin(ctx, cfg.Admin)
	switch {
	case errors.Is(err, seed.ErrAdminEmailMissing):
		c.Logger.Warn("admin bootstrap skipped; the panel will have no accounts",
			slog.String("hint", "set ADMIN_EMAIL and ADMIN_PASSWORD"))
	case err != nil:
		return fmt.Errorf("seed admin: %w", err)
	default:
		reportAdmin(c.Logger, admin)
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
		slog.Int("posts_db", res.Posts),
		slog.Int("posts_mdx", articles),
		slog.Int("posts_archived", archived),
		slog.Int("settings", res.Settings),
	)
	return nil
}

// reportAdmin prints the bootstrap outcome.
//
// A generated password goes to STDOUT, never through the logger. In production
// the logger is a JSON handler feeding Promtail into Loki, so logging the
// credential would persist it, ship it, and index it — three copies of a secret
// whose entire design is that only one exists. The operator's terminal is the one
// place it can be shown and then be gone.
func reportAdmin(log *slog.Logger, res *seed.AdminResult) {
	action := "already present"
	if res.Created {
		action = "created"
	}
	log.Info("admin account "+action,
		slog.String("email", res.Email),
		slog.Bool("password_written", res.PasswordSet),
		slog.Bool("admin_role_granted", res.RoleAttached),
	)

	if res.GeneratedPassword == "" {
		return
	}
	fmt.Printf(`
  ┌──────────────────────────────────────────────────────────────┐
  │  ADMIN PASSWORD GENERATED — shown once, not stored anywhere   │
  └──────────────────────────────────────────────────────────────┘

    email     %s
    password  %s

  Sign in at /admin, then change it. To choose your own instead,
  set ADMIN_PASSWORD and re-run: it will be applied on the next seed.

`, res.Email, res.GeneratedPassword)
}
