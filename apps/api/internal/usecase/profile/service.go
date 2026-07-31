// Package profile holds the use cases that describe the person: skills,
// employment, education, languages, contact channels, and the derived statistics
// the landing page counts up.
package profile

import (
	"context"
	"log/slog"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/cached"
)

// Service reads profile data.
type Service struct {
	repo     domain.ProfileRepository
	projects ProjectCounter
	settings domain.SettingsRepository
	cache    domain.Cache
	clock    domain.Clock
	log      *slog.Logger
}

// ProjectCounter is the subset of the project port the statistics need.
type ProjectCounter interface {
	Count(ctx context.Context, f domain.ProjectFilter) (int64, error)
}

// New constructs the service.
func New(
	repo domain.ProfileRepository,
	projects ProjectCounter,
	settings domain.SettingsRepository,
	cache domain.Cache,
	clock domain.Clock,
	log *slog.Logger,
) *Service {
	return &Service{
		repo:     repo,
		projects: projects,
		settings: settings,
		cache:    cache,
		clock:    clock,
		log:      log,
	}
}

// Profile is the aggregate the /about and /resume pages render.
//
// One payload rather than eight endpoints. These pages need all of it to render a
// single coherent view, and eight round trips from a Server Component would
// serialise into eight times the latency for no benefit — nothing here is
// independently useful or independently cacheable.
type Profile struct {
	SkillGroups  []domain.SkillGroup
	Experiences  []domain.Experience
	Education    []domain.Education
	Certificates []domain.Certificate
	Testimonials []domain.Testimonial
	Languages    []domain.Language
	SocialLinks  []domain.SocialLink
	Timeline     []domain.TimelineEntry
	Settings     domain.SettingsMap
}

// Full returns the complete public profile.
//
// Certificates and testimonials come back empty until real entries exist, and that
// is a valid state rather than a degraded one — the renderer's contract is to omit
// the section entirely, not to show "no testimonials yet".
func (s *Service) Full(ctx context.Context) (*Profile, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceProfile, "full", cached.TTLProfile,
		s.loadFull,
	)
}

func (s *Service) loadFull(ctx context.Context) (*Profile, error) {
	// Sequential rather than concurrent. Eight small indexed reads against a local
	// connection pool cost well under a millisecond each; fanning them out across
	// goroutines would consume eight pool connections per request and turn a
	// single slow query into pool exhaustion under load. Concurrency here would
	// be a performance trade made against the wrong resource.
	skills, err := s.repo.SkillGroups(ctx)
	if err != nil {
		return nil, err
	}
	experiences, err := s.repo.Experiences(ctx)
	if err != nil {
		return nil, err
	}
	education, err := s.repo.Education(ctx)
	if err != nil {
		return nil, err
	}
	certificates, err := s.repo.Certificates(ctx)
	if err != nil {
		return nil, err
	}
	testimonials, err := s.repo.Testimonials(ctx, true)
	if err != nil {
		return nil, err
	}
	languages, err := s.repo.Languages(ctx)
	if err != nil {
		return nil, err
	}
	social, err := s.repo.SocialLinks(ctx, true)
	if err != nil {
		return nil, err
	}
	timeline, err := s.repo.Timeline(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := s.settings.Public(ctx)
	if err != nil {
		return nil, err
	}

	return &Profile{
		SkillGroups:  skills,
		Experiences:  experiences,
		Education:    education,
		Certificates: certificates,
		Testimonials: testimonials,
		Languages:    languages,
		SocialLinks:  social,
		Timeline:     timeline,
		Settings:     settings,
	}, nil
}

// Stats is the landing page's counter row.
type Stats struct {
	// YearsExperience is the union of employment intervals, not their sum — two
	// of the roles overlap, and summing them would overstate experience by years.
	YearsExperience float32
	ProjectCount    int64
	CompanyCount    int
	// TechCount is distinct technologies across every role, which is a more
	// honest "technologies used" figure than counting skill rows: the skills table
	// is editorial and can list something used once.
	TechCount int
}

// Stats returns the derived headline numbers.
//
// Derived on read rather than stored. A stored "3+ years" goes stale silently and
// nobody notices until it says three years for the fifth year running.
func (s *Service) Stats(ctx context.Context) (*Stats, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceStats, "profile", cached.TTLStats,
		s.loadStats,
	)
}

func (s *Service) loadStats(ctx context.Context) (*Stats, error) {
	years, err := s.repo.TotalExperienceYears(ctx, s.clock.Now())
	if err != nil {
		return nil, err
	}

	projects, err := s.projects.Count(ctx, domain.ProjectFilter{Status: domain.ProjectPublished})
	if err != nil {
		return nil, err
	}

	experiences, err := s.repo.Experiences(ctx)
	if err != nil {
		return nil, err
	}

	companies := make(map[string]struct{}, len(experiences))
	tech := make(map[string]struct{})
	for _, e := range experiences {
		companies[e.Company] = struct{}{}
		for _, t := range e.TechStack {
			tech[t] = struct{}{}
		}
	}

	return &Stats{
		YearsExperience: years,
		ProjectCount:    projects,
		CompanyCount:    len(companies),
		TechCount:       len(tech),
	}, nil
}

// Settings returns the public settings map on its own, for pages that need site
// copy without the full profile.
func (s *Service) Settings(ctx context.Context) (domain.SettingsMap, error) {
	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceSettings, "public", cached.TTLSettings,
		s.settings.Public,
	)
}
