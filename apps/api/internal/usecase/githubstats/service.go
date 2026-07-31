// Package githubstats wraps the GitHub source with caching and graceful
// degradation.
package githubstats

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/cached"
)

// staleTTL is how long a last-known-good copy is kept beyond its freshness window.
//
// Two-tier caching, and the second tier is what makes the heatmap resilient: the
// fresh copy expires after GITHUB_CACHE_TTL, but a stale copy survives a week. If
// GitHub is down or the token has expired, the page shows last week's heatmap
// instead of an empty grid — visibly slightly out of date, which is far better than
// visibly broken.
const staleTTL = 7 * 24 * time.Hour

// calendarWindow is how far back the heatmap reaches. GitHub's own profile graph
// shows one year, so matching it makes the widget recognisable.
const calendarWindow = 365 * 24 * time.Hour

// Service reads GitHub activity.
type Service struct {
	source   domain.GitHubSource
	cache    domain.Cache
	clock    domain.Clock
	log      *slog.Logger
	username string
	ttl      time.Duration
}

// New constructs the service.
func New(source domain.GitHubSource, cache domain.Cache, clock domain.Clock, log *slog.Logger, username string, ttl time.Duration) *Service {
	if ttl <= 0 {
		ttl = cached.TTLGitHub
	}
	return &Service{
		source:   source,
		cache:    cache,
		clock:    clock,
		log:      log,
		username: username,
		ttl:      ttl,
	}
}

// Activity is the /opensource and landing-page payload.
type Activity struct {
	Calendar     *domain.ContributionCalendar
	Repositories []domain.Repository
	Pinned       []domain.Repository
	Languages    []domain.LanguageStat
	Commits      []domain.Commit
	Username     string

	// FetchedAt lets the UI show "updated 3 hours ago", which is the honest way
	// to present cached third-party data.
	FetchedAt time.Time
}

// Activity returns everything the GitHub widgets need.
//
// Never returns ErrDegraded to the caller when a stale copy exists — the caller
// receives data and a note that it is stale. The degraded path is only for the case
// where there is nothing at all to show.
func (s *Service) Activity(ctx context.Context) (*Activity, error) {
	if s.source == nil {
		return nil, degraded("GitHub integration is not configured")
	}

	fresh, err := cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceGitHub, "activity", s.ttl,
		s.load,
	)
	if err == nil {
		// Refresh the stale copy on every successful fetch, so the fallback is
		// always the most recent known-good state rather than the first one ever
		// recorded.
		s.storeStale(ctx, fresh)
		return fresh, nil
	}

	// Fetch failed. Fall back to the stale copy before giving up.
	if stale, ok := s.loadStale(ctx); ok {
		s.log.Warn("serving stale github activity",
			slog.Time("fetched_at", stale.FetchedAt),
			slog.String("error", err.Error()))
		return stale, nil
	}

	// Nothing cached and nothing fetchable. ErrDegraded rather than a 5xx: a
	// missing token is a configuration gap, not a server fault, and the page it
	// appears on is otherwise entirely healthy.
	if errors.Is(err, domain.ErrDegraded) {
		return nil, err
	}
	return nil, degraded(err.Error())
}

func (s *Service) load(ctx context.Context) (*Activity, error) {
	now := s.clock.Now()
	from := now.Add(-calendarWindow)

	// The calendar is the reason this integration exists, so its failure fails the
	// whole load and triggers the stale fallback. The others are enrichment: a
	// failure there degrades that one widget rather than the page.
	calendar, err := s.source.ContributionCalendar(ctx, s.username, from, now)
	if err != nil {
		return nil, err
	}

	out := &Activity{
		Calendar:  calendar,
		Username:  s.username,
		FetchedAt: now,
	}

	if repos, err := s.source.Repositories(ctx, s.username, 12); err != nil {
		s.log.Warn("github repositories unavailable", slog.String("error", err.Error()))
	} else {
		out.Repositories = repos
	}

	if pinned, err := s.source.PinnedRepositories(ctx, s.username); err != nil {
		s.log.Warn("github pinned repositories unavailable", slog.String("error", err.Error()))
	} else {
		out.Pinned = pinned
	}

	if langs, err := s.source.LanguageBreakdown(ctx, s.username); err != nil {
		s.log.Warn("github language breakdown unavailable", slog.String("error", err.Error()))
	} else {
		out.Languages = langs
	}

	if commits, err := s.source.RecentCommits(ctx, s.username, 8); err != nil {
		s.log.Warn("github recent commits unavailable", slog.String("error", err.Error()))
	} else {
		out.Commits = commits
	}

	return out, nil
}

// storeStale writes the last-known-good copy.
//
// Written OUTSIDE the epoch namespace, deliberately. An epoch bump must not orphan
// the fallback — that would delete the safety net at exactly the moment content is
// changing.
func (s *Service) storeStale(ctx context.Context, a *Activity) {
	if s.cache == nil || a == nil {
		return
	}
	if err := s.cache.Set(ctx, staleKey, a, staleTTL); err != nil {
		s.log.Warn("failed to store stale github copy", slog.String("error", err.Error()))
	}
}

func (s *Service) loadStale(ctx context.Context) (*Activity, bool) {
	if s.cache == nil {
		return nil, false
	}
	var a Activity
	found, err := s.cache.Get(ctx, staleKey, &a)
	if err != nil || !found {
		return nil, false
	}
	return &a, true
}

// staleKey sits outside the epoch-versioned key space — see storeStale.
const staleKey = "github:activity:stale"

func degraded(reason string) error {
	return &degradedError{reason: reason}
}

// degradedError carries a human-readable reason while still matching
// errors.Is(err, domain.ErrDegraded), so the response layer can put the reason in
// meta.reason without a second error type at the transport boundary.
type degradedError struct{ reason string }

func (e *degradedError) Error() string { return e.reason }
func (e *degradedError) Unwrap() error { return domain.ErrDegraded }
