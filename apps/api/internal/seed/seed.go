package seed

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// Runner applies the seed data.
type Runner struct {
	projects *postgres.ProjectRepo
	posts    *postgres.BlogRepo
	profile  *postgres.ProfileRepo
	taxonomy *postgres.TaxonomyRepo
	settings *postgres.SettingsRepo
	// users is used only by SeedAdmin. Nil disables the admin bootstrap rather
	// than panicking, so a caller that only wants content is not forced to wire it.
	users *postgres.UserRepo
	log   *slog.Logger
}

// NewRunner constructs the seeder.
func NewRunner(
	projects *postgres.ProjectRepo,
	posts *postgres.BlogRepo,
	profile *postgres.ProfileRepo,
	taxonomy *postgres.TaxonomyRepo,
	settings *postgres.SettingsRepo,
	users *postgres.UserRepo,
	log *slog.Logger,
) *Runner {
	return &Runner{
		projects: projects,
		posts:    posts,
		profile:  profile,
		taxonomy: taxonomy,
		settings: settings,
		users:    users,
		log:      log,
	}
}

// Result reports what the run did.
type Result struct {
	Categories  int
	SkillGroups int
	Skills      int
	Experiences int
	Education   int
	Languages   int
	SocialLinks int
	Timeline    int
	Projects    int
	Posts       int
	Settings    int
}

// Run applies every seed, idempotently.
//
// Idempotence is the requirement that shapes this whole file. `make seed` has to be
// safe to run on a database that is empty, partially seeded, or fully seeded — during
// development it will be run all three ways, usually by accident. Every write is an
// upsert on a natural key, so a second run updates rather than duplicating or
// failing on a unique constraint.
//
// Ordered by dependency: categories before projects that reference them, skill groups
// before skills.
func (r *Runner) Run(ctx context.Context) (*Result, error) {
	res := &Result{}

	categoryIDs, err := r.seedCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("seed categories: %w", err)
	}
	res.Categories = len(categoryIDs)

	groups, skills, err := r.seedSkills(ctx)
	if err != nil {
		return nil, fmt.Errorf("seed skills: %w", err)
	}
	res.SkillGroups, res.Skills = groups, skills

	if res.Experiences, err = r.seedExperiences(ctx); err != nil {
		return nil, fmt.Errorf("seed experiences: %w", err)
	}
	if res.Education, err = r.seedEducation(ctx); err != nil {
		return nil, fmt.Errorf("seed education: %w", err)
	}
	if res.Languages, err = r.seedLanguages(ctx); err != nil {
		return nil, fmt.Errorf("seed languages: %w", err)
	}
	if res.SocialLinks, err = r.seedSocialLinks(ctx); err != nil {
		return nil, fmt.Errorf("seed social links: %w", err)
	}
	if res.Timeline, err = r.seedTimeline(ctx); err != nil {
		return nil, fmt.Errorf("seed timeline: %w", err)
	}
	if res.Projects, err = r.seedProjects(ctx, categoryIDs); err != nil {
		return nil, fmt.Errorf("seed projects: %w", err)
	}
	if res.Posts, err = r.seedPosts(ctx, categoryIDs); err != nil {
		return nil, fmt.Errorf("seed posts: %w", err)
	}
	if res.Settings, err = r.seedSettings(ctx); err != nil {
		return nil, fmt.Errorf("seed settings: %w", err)
	}

	// Stated explicitly in the output rather than left as an absence, so nobody
	// later reads the empty tables as a seed that half-failed.
	r.log.Info("certificates and testimonials intentionally left empty",
		slog.String("reason", "the résumé lists no certificates, and a fabricated testimonial "+
			"attributes words to a real person; both sections auto-hide while empty"))

	return res, nil
}

func (r *Runner) seedCategories(ctx context.Context) (map[string]uuid.UUID, error) {
	ids := make(map[string]uuid.UUID, len(Categories))

	for _, c := range Categories {
		category := c
		if err := r.taxonomy.UpsertCategory(ctx, &category); err != nil {
			return nil, err
		}
		// Re-read rather than trusting the ID the upsert generated: on a second run
		// the row already existed with a different ID, and ON CONFLICT DO UPDATE
		// leaves the original in place. Using the generated one would attach every
		// project to a category that is not there.
		//
		// Looked up by the entry's OWN kind, not a hardcoded one. Uniqueness is on
		// (kind, slug), so a blog category read back as a project category returns
		// not-found — which is what happened the moment blog categories were added
		// to a lookup that assumed every category was a project's.
		existing, err := r.taxonomy.CategoryBySlug(ctx, category.Kind, category.Slug)
		if err != nil {
			return nil, err
		}
		// Keyed by kind AND slug for the same reason the constraint is: two
		// categories may legitimately share a slug across kinds, and a map keyed on
		// slug alone would silently hand a project the blog category's ID.
		ids[string(category.Kind)+":"+category.Slug] = existing.ID
	}
	return ids, nil
}

func (r *Runner) seedSkills(ctx context.Context) (groups, skills int, err error) {
	// Existing groups are indexed by slug so a re-run updates them in place.
	existing, err := r.profile.SkillGroups(ctx)
	if err != nil {
		return 0, 0, err
	}
	bySlug := make(map[string]domain.SkillGroup, len(existing))
	for _, g := range existing {
		bySlug[g.Slug] = g
	}

	for i, gs := range SkillGroups {
		group := domain.SkillGroup{
			Slug:      gs.Slug,
			Name:      gs.Name,
			Icon:      gs.Icon,
			SortOrder: i,
		}

		if prior, ok := bySlug[gs.Slug]; ok {
			group.ID = prior.ID
			if err := r.profile.UpdateSkillGroup(ctx, &group); err != nil {
				return 0, 0, err
			}
		} else if err := r.profile.CreateSkillGroup(ctx, &group); err != nil {
			return 0, 0, err
		}
		groups++

		// Skills are keyed by (group_id, name), which the schema enforces as
		// unique. Existing names are matched so a re-run updates icons and order
		// rather than failing on the constraint.
		priorSkills := map[string]domain.Skill{}
		if prior, ok := bySlug[gs.Slug]; ok {
			for _, s := range prior.Skills {
				priorSkills[s.Name] = s
			}
		}

		for j, ss := range gs.Skills {
			skill := domain.Skill{
				GroupID:   group.ID,
				Name:      ss.Name,
				Icon:      ss.Icon,
				Featured:  ss.Featured,
				SortOrder: j,
			}
			if prior, ok := priorSkills[ss.Name]; ok {
				skill.ID = prior.ID
				if err := r.profile.UpdateSkill(ctx, &skill); err != nil {
					return 0, 0, err
				}
			} else if err := r.profile.CreateSkill(ctx, &skill); err != nil {
				return 0, 0, err
			}
			skills++
		}
	}
	return groups, skills, nil
}

func (r *Runner) seedExperiences(ctx context.Context) (int, error) {
	existing, err := r.profile.Experiences(ctx)
	if err != nil {
		return 0, err
	}
	// Keyed on company + title. There is no unique constraint on experiences —
	// somebody can hold two titles at one company over time — so the seed matches
	// on the pair that identifies a résumé line.
	prior := make(map[string]domain.Experience, len(existing))
	for _, e := range existing {
		prior[e.Company+"|"+e.Title] = e
	}

	for _, seedExp := range Experiences {
		exp := seedExp
		if match, ok := prior[exp.Company+"|"+exp.Title]; ok {
			exp.ID = match.ID
			if err := r.profile.UpdateExperience(ctx, &exp); err != nil {
				return 0, err
			}
			continue
		}
		if err := r.profile.CreateExperience(ctx, &exp); err != nil {
			return 0, err
		}
	}
	return len(Experiences), nil
}

func (r *Runner) seedEducation(ctx context.Context) (int, error) {
	existing, err := r.profile.Education(ctx)
	if err != nil {
		return 0, err
	}
	prior := make(map[string]domain.Education, len(existing))
	for _, e := range existing {
		prior[e.Institution] = e
	}

	for _, seedEdu := range Education {
		edu := seedEdu
		if match, ok := prior[edu.Institution]; ok {
			edu.ID = match.ID
			if err := r.profile.UpdateEducation(ctx, &edu); err != nil {
				return 0, err
			}
			continue
		}
		if err := r.profile.CreateEducation(ctx, &edu); err != nil {
			return 0, err
		}
	}
	return len(Education), nil
}

func (r *Runner) seedLanguages(ctx context.Context) (int, error) {
	for _, seedLang := range Languages {
		lang := seedLang
		// UpsertLanguage keys on name, which the schema enforces as unique.
		if err := r.profile.UpsertLanguage(ctx, &lang); err != nil {
			return 0, err
		}
	}
	return len(Languages), nil
}

func (r *Runner) seedSocialLinks(ctx context.Context) (int, error) {
	for _, seedLink := range SocialLinks {
		link := seedLink
		if err := r.profile.UpsertSocialLink(ctx, &link); err != nil {
			return 0, err
		}
	}
	return len(SocialLinks), nil
}

func (r *Runner) seedTimeline(ctx context.Context) (int, error) {
	existing, err := r.profile.Timeline(ctx)
	if err != nil {
		return 0, err
	}
	prior := make(map[string]domain.TimelineEntry, len(existing))
	for _, t := range existing {
		prior[t.Title+"|"+t.Subtitle] = t
	}

	for _, seedEntry := range Timeline {
		entry := seedEntry
		if match, ok := prior[entry.Title+"|"+entry.Subtitle]; ok {
			entry.ID = match.ID
			if err := r.profile.UpdateTimelineEntry(ctx, &entry); err != nil {
				return 0, err
			}
			continue
		}
		if err := r.profile.CreateTimelineEntry(ctx, &entry); err != nil {
			return 0, err
		}
	}
	return len(Timeline), nil
}

func (r *Runner) seedProjects(ctx context.Context, categoryIDs map[string]uuid.UUID) (int, error) {
	for _, ps := range Projects {
		proj := ps.Project

		id, ok := categoryIDs[string(domain.CategoryProject)+":"+ps.CategorySlug]
		if !ok {
			// A hard failure, not a warning. A project pointing at a category slug
			// that was never seeded means this file and data.go have drifted apart,
			// and silently leaving it uncategorised would hide that.
			return 0, fmt.Errorf("project %q references unknown category %q",
				proj.Slug, ps.CategorySlug)
		}
		proj.CategoryID = &id

		if err := r.projects.UpsertBySlug(ctx, &proj); err != nil {
			return 0, err
		}
	}
	return len(Projects), nil
}

// seedPosts writes the database-authored articles.
//
// File-authored articles are NOT seeded here — they are indexed from
// apps/web/content/blog by internal/blogsync, which the seed command runs after
// this. The two paths stay separate on purpose: mixing them would mean a file's
// content had a second source of truth in Go, and the two would drift the first
// time somebody edited one of them.
func (r *Runner) seedPosts(ctx context.Context, categoryIDs map[string]uuid.UUID) (int, error) {
	for _, ps := range Posts {
		post := ps.Post

		if ps.CategorySlug != "" {
			id, ok := categoryIDs[string(domain.CategoryBlog)+":"+ps.CategorySlug]
			if !ok {
				return 0, fmt.Errorf("post %q references unknown blog category %q",
					post.Slug, ps.CategorySlug)
			}
			post.CategoryID = &id
		}

		// Computed rather than declared, so it cannot disagree with the body it
		// describes after an edit.
		post.ReadingMinutes = domain.ReadingMinutes(post.Body)

		if err := r.posts.UpsertBySlug(ctx, &post); err != nil {
			return 0, err
		}

		// After the upsert: on a re-run the surviving row keeps its original ID,
		// and UpsertBySlug reads that back onto post.ID so the tags attach to the
		// right article rather than to the ID generated a moment ago.
		tagIDs, err := r.taxonomy.EnsureTags(ctx, ps.Tags)
		if err != nil {
			return 0, err
		}
		if err := r.posts.ReplaceTags(ctx, post.ID, tagIDs); err != nil {
			return 0, err
		}
	}
	return len(Posts), nil
}

func (r *Runner) seedSettings(ctx context.Context) (int, error) {
	settings := make([]domain.Setting, 0, len(Settings))
	for _, s := range Settings {
		settings = append(settings, domain.Setting{
			Key:         s.Key,
			Value:       s.Value,
			Kind:        s.Kind,
			Group:       s.Group,
			Label:       s.Label,
			Description: s.Description,
			IsPublic:    s.IsPublic,
			SortOrder:   s.SortOrder,
		})
	}

	// One transaction for the whole batch. A partially-applied settings seed would
	// leave the site with a new hero headline and the old subheadline.
	if err := r.settings.UpsertMany(ctx, settings); err != nil {
		return 0, err
	}
	return len(settings), nil
}

// ErrEmptySeed guards against a seed run that would write nothing, which almost
// always means a build tag or a filter removed the data rather than that the data is
// legitimately empty.
var ErrEmptySeed = errors.New("seed data is empty")

// Validate checks the seed data before any write.
//
// Fails fast and locally. Without it, a missing required field surfaces as a CHECK
// constraint violation from Postgres partway through the run, having already written
// half the content.
func Validate() error {
	if len(Projects) == 0 || len(Experiences) == 0 || len(SkillGroups) == 0 {
		return ErrEmptySeed
	}

	seen := make(map[string]struct{}, len(Projects))
	for _, ps := range Projects {
		p := ps.Project
		switch {
		case p.Slug == "":
			return fmt.Errorf("project %q has no slug", p.Title)
		case p.Title == "":
			return fmt.Errorf("project %q has no title", p.Slug)
		case p.Summary == "":
			return fmt.Errorf("project %q has no summary", p.Slug)
		case !p.Status.Valid():
			return fmt.Errorf("project %q has invalid status %q", p.Slug, p.Status)
		}
		if _, dup := seen[p.Slug]; dup {
			// Would otherwise upsert onto itself and silently produce one row where
			// two were intended.
			return fmt.Errorf("duplicate project slug %q", p.Slug)
		}
		seen[p.Slug] = struct{}{}
	}

	for _, e := range Experiences {
		if e.Company == "" || e.Title == "" {
			return fmt.Errorf("experience %q/%q is missing company or title", e.Company, e.Title)
		}
		if e.EndedAt != nil && e.EndedAt.Before(e.StartedAt) {
			// Mirrors the experiences_dates_ordered CHECK, caught here so the error
			// names the role instead of the constraint.
			return fmt.Errorf("experience %q at %q ends before it starts", e.Title, e.Company)
		}
	}

	for _, s := range Settings {
		if s.Key == "" {
			return fmt.Errorf("setting with label %q has no key", s.Label)
		}
		if !s.Kind.Valid() {
			return fmt.Errorf("setting %q has invalid kind %q", s.Key, s.Kind)
		}
	}

	return nil
}
