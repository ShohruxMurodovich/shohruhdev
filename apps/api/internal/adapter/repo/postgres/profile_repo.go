package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// ProfileRepo implements domain.ProfileRepository — everything that describes the
// person, as opposed to the work.
type ProfileRepo struct {
	db *gorm.DB
}

// NewProfileRepo constructs the repository.
func NewProfileRepo(db *gorm.DB) *ProfileRepo { return &ProfileRepo{db: db} }

var _ domain.ProfileRepository = (*ProfileRepo)(nil)

const skillsTable = "skills"

// ---------------------------------------------------------------------------
// skills
// ---------------------------------------------------------------------------

// SkillGroups returns every group with its skills nested, in display order.
func (r *ProfileRepo) SkillGroups(ctx context.Context) ([]domain.SkillGroup, error) {
	var rows []model.SkillGroup
	err := r.db.WithContext(ctx).
		Preload("Skills", func(db *gorm.DB) *gorm.DB {
			// Ordered inside the preload. GORM issues the association as a second
			// query, so an ORDER BY on the outer query would not reach it and the
			// skills would render in insertion order.
			return db.Order("skills.sort_order ASC, skills.name ASC")
		}).
		Order("sort_order ASC").
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}

	out := make([]domain.SkillGroup, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// CreateSkillGroup inserts a group.
func (r *ProfileRepo) CreateSkillGroup(ctx context.Context, g *domain.SkillGroup) error {
	if g.ID == uuid.Nil {
		g.ID = domain.NewID()
	}
	row := model.SkillGroupFromDomain(*g)
	if err := r.db.WithContext(ctx).Omit(clause.Associations).Create(&row).Error; err != nil {
		return translate(err)
	}
	g.CreatedAt, g.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpdateSkillGroup replaces a group's mutable columns.
func (r *ProfileRepo) UpdateSkillGroup(ctx context.Context, g *domain.SkillGroup) error {
	row := model.SkillGroupFromDomain(*g)
	res := r.db.WithContext(ctx).
		Model(&model.SkillGroup{}).
		Where("id = ?", g.ID).
		Omit(clause.Associations).
		Select("slug", "name", "icon", "sort_order").
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// DeleteSkillGroup removes a group.
//
// A hard delete: skill_groups has no deleted_at, because the schema treats
// taxonomy as referential structure rather than content. The skills cascade via
// the foreign key, which is intentional — a group with no home is not useful.
func (r *ProfileRepo) DeleteSkillGroup(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.SkillGroup{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// Skills returns every skill, flat, in display order.
func (r *ProfileRepo) Skills(ctx context.Context) ([]domain.Skill, error) {
	var rows []model.Skill
	err := r.db.WithContext(ctx).
		Order("sort_order ASC, name ASC").
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}
	out := make([]domain.Skill, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// CreateSkill inserts a skill.
func (r *ProfileRepo) CreateSkill(ctx context.Context, s *domain.Skill) error {
	if s.ID == uuid.Nil {
		s.ID = domain.NewID()
	}
	row := model.SkillFromDomain(*s)
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return translate(err)
	}
	s.CreatedAt, s.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpdateSkill replaces a skill's mutable columns.
func (r *ProfileRepo) UpdateSkill(ctx context.Context, s *domain.Skill) error {
	row := model.SkillFromDomain(*s)
	res := r.db.WithContext(ctx).
		Model(&model.Skill{}).
		Where("id = ?", s.ID).
		Select("group_id", "name", "icon", "level", "years_experience", "featured", "sort_order").
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// DeleteSkill removes a skill.
func (r *ProfileRepo) DeleteSkill(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Skill{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ReorderSkills rewrites sort_order to match the given sequence.
func (r *ProfileRepo) ReorderSkills(ctx context.Context, orderedIDs []uuid.UUID) error {
	return reorder(r.db.WithContext(ctx), skillsTable, orderedIDs)
}

// ---------------------------------------------------------------------------
// experiences
// ---------------------------------------------------------------------------

// Experiences returns employment history, most recent first.
//
// NULLS FIRST on ended_at is load-bearing: a NULL end date means "present", which
// is chronologically the latest thing. Default DESC ordering puts NULLs last in
// Postgres, which would bury the current role at the bottom of the timeline.
func (r *ProfileRepo) Experiences(ctx context.Context) ([]domain.Experience, error) {
	var rows []model.Experience
	err := r.db.WithContext(ctx).
		Preload("CompanyLogo").
		Order("ended_at DESC NULLS FIRST, started_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}
	out := make([]domain.Experience, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// ExperienceByID loads one role.
func (r *ProfileRepo) ExperienceByID(ctx context.Context, id uuid.UUID) (*domain.Experience, error) {
	var row model.Experience
	if err := r.db.WithContext(ctx).
		Preload("CompanyLogo").
		First(&row, "id = ?", id).Error; err != nil {
		return nil, translate(err)
	}
	out := row.ToDomain()
	return &out, nil
}

// CreateExperience inserts a role.
func (r *ProfileRepo) CreateExperience(ctx context.Context, e *domain.Experience) error {
	if e.ID == uuid.Nil {
		e.ID = domain.NewID()
	}
	row := model.ExperienceFromDomain(*e)
	if err := r.db.WithContext(ctx).Omit(clause.Associations).Create(&row).Error; err != nil {
		return translate(err)
	}
	e.CreatedAt, e.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpdateExperience replaces a role's mutable columns.
func (r *ProfileRepo) UpdateExperience(ctx context.Context, e *domain.Experience) error {
	row := model.ExperienceFromDomain(*e)
	res := r.db.WithContext(ctx).
		Model(&model.Experience{}).
		Where("id = ?", e.ID).
		Omit(clause.Associations).
		Select(
			"company", "title", "location", "employment_type",
			"summary", "highlights", "tech_stack",
			"company_url", "company_logo_id",
			"started_at", "ended_at", "sort_order",
		).
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// DeleteExperience removes a role.
func (r *ProfileRepo) DeleteExperience(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Experience{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// TotalExperienceYears returns the length of the UNION of every employment
// interval, in years.
//
// The union, not the sum. Two of these roles overlap — the résumé's BM-Agency lead
// role was part-time and concurrent with REALSOFT — so adding durations would
// count that period twice and claim roughly five years of experience where the
// résumé says three. A landing-page counter that overstates experience is worse
// than no counter.
//
// range_agg merges overlapping tstzranges into a multirange; unnest expands that
// back into its disjoint component ranges, which is exactly the union. Divided by
// the mean Julian year (365.25 days) so leap years do not skew the result.
func (r *ProfileRepo) TotalExperienceYears(ctx context.Context, now time.Time) (float32, error) {
	var years float32

	err := r.db.WithContext(ctx).
		Raw(`
			SELECT COALESCE(SUM(EXTRACT(EPOCH FROM (upper(r) - lower(r)))), 0) / 31557600.0
			FROM (
				SELECT unnest(
					range_agg(tstzrange(started_at, COALESCE(ended_at, ?), '[)'))
				) AS r
				FROM experiences
			) merged
		`, now).
		Scan(&years).Error
	if err != nil {
		return 0, translate(err)
	}
	return years, nil
}

// ---------------------------------------------------------------------------
// timeline
// ---------------------------------------------------------------------------

// Timeline returns career milestones, most recent first.
func (r *ProfileRepo) Timeline(ctx context.Context) ([]domain.TimelineEntry, error) {
	var rows []model.TimelineEntry
	err := r.db.WithContext(ctx).
		Order("occurred_at DESC, sort_order ASC").
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}
	out := make([]domain.TimelineEntry, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// CreateTimelineEntry inserts a milestone.
func (r *ProfileRepo) CreateTimelineEntry(ctx context.Context, t *domain.TimelineEntry) error {
	if t.ID == uuid.Nil {
		t.ID = domain.NewID()
	}
	row := model.TimelineEntryFromDomain(*t)
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return translate(err)
	}
	t.CreatedAt, t.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpdateTimelineEntry replaces a milestone's mutable columns.
func (r *ProfileRepo) UpdateTimelineEntry(ctx context.Context, t *domain.TimelineEntry) error {
	row := model.TimelineEntryFromDomain(*t)
	res := r.db.WithContext(ctx).
		Model(&model.TimelineEntry{}).
		Where("id = ?", t.ID).
		Select("kind", "title", "subtitle", "description", "icon", "url",
			"occurred_at", "ended_at", "is_milestone", "sort_order").
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// DeleteTimelineEntry removes a milestone.
func (r *ProfileRepo) DeleteTimelineEntry(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.TimelineEntry{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ---------------------------------------------------------------------------
// education
// ---------------------------------------------------------------------------

// Education returns qualifications, most recent first.
func (r *ProfileRepo) Education(ctx context.Context) ([]domain.Education, error) {
	var rows []model.Education
	err := r.db.WithContext(ctx).
		Preload("Logo").
		Order("ended_at DESC NULLS FIRST, started_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}
	out := make([]domain.Education, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// CreateEducation inserts a qualification.
func (r *ProfileRepo) CreateEducation(ctx context.Context, e *domain.Education) error {
	if e.ID == uuid.Nil {
		e.ID = domain.NewID()
	}
	row := model.EducationFromDomain(*e)
	if err := r.db.WithContext(ctx).Omit(clause.Associations).Create(&row).Error; err != nil {
		return translate(err)
	}
	e.CreatedAt, e.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpdateEducation replaces a qualification's mutable columns.
func (r *ProfileRepo) UpdateEducation(ctx context.Context, e *domain.Education) error {
	row := model.EducationFromDomain(*e)
	res := r.db.WithContext(ctx).
		Model(&model.Education{}).
		Where("id = ?", e.ID).
		Omit(clause.Associations).
		Select("institution", "degree", "field", "location", "description", "grade",
			"started_at", "ended_at", "is_expected", "logo_id", "sort_order").
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// DeleteEducation removes a qualification.
func (r *ProfileRepo) DeleteEducation(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Education{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ---------------------------------------------------------------------------
// certificates
// ---------------------------------------------------------------------------

// Certificates returns credentials, most recent first.
//
// Returning an empty slice is the expected state, not a failure: the résumé lists
// no certificates. Callers must render nothing rather than an empty-state message.
func (r *ProfileRepo) Certificates(ctx context.Context) ([]domain.Certificate, error) {
	var rows []model.Certificate
	err := r.db.WithContext(ctx).
		Preload("Image").
		Order("sort_order ASC, issued_at DESC").
		Find(&rows).Error
	if err != nil {
		return nil, translate(err)
	}
	out := make([]domain.Certificate, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// CreateCertificate inserts a credential.
func (r *ProfileRepo) CreateCertificate(ctx context.Context, c *domain.Certificate) error {
	if c.ID == uuid.Nil {
		c.ID = domain.NewID()
	}
	row := model.CertificateFromDomain(*c)
	if err := r.db.WithContext(ctx).Omit(clause.Associations).Create(&row).Error; err != nil {
		return translate(err)
	}
	c.CreatedAt, c.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpdateCertificate replaces a credential's mutable columns.
func (r *ProfileRepo) UpdateCertificate(ctx context.Context, c *domain.Certificate) error {
	row := model.CertificateFromDomain(*c)
	res := r.db.WithContext(ctx).
		Model(&model.Certificate{}).
		Where("id = ?", c.ID).
		Omit(clause.Associations).
		Select("name", "issuer", "description", "credential_id", "credential_url",
			"issued_at", "expires_at", "image_id", "sort_order").
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// DeleteCertificate removes a credential.
func (r *ProfileRepo) DeleteCertificate(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Certificate{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ---------------------------------------------------------------------------
// testimonials
// ---------------------------------------------------------------------------

// Testimonials returns quotes; publishedOnly is what public callers pass.
//
// Also expected to be empty. A testimonial puts words in a named person's mouth,
// so there is no acceptable placeholder.
func (r *ProfileRepo) Testimonials(ctx context.Context, publishedOnly bool) ([]domain.Testimonial, error) {
	q := r.db.WithContext(ctx).Preload("Avatar")
	if publishedOnly {
		q = q.Where("is_published")
	}

	var rows []model.Testimonial
	if err := q.Order("sort_order ASC, received_at DESC NULLS LAST").
		Find(&rows).Error; err != nil {
		return nil, translate(err)
	}
	out := make([]domain.Testimonial, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// CreateTestimonial inserts a quote.
func (r *ProfileRepo) CreateTestimonial(ctx context.Context, t *domain.Testimonial) error {
	if t.ID == uuid.Nil {
		t.ID = domain.NewID()
	}
	row := model.TestimonialFromDomain(*t)
	if err := r.db.WithContext(ctx).Omit(clause.Associations).Create(&row).Error; err != nil {
		return translate(err)
	}
	t.CreatedAt, t.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return nil
}

// UpdateTestimonial replaces a quote's mutable columns.
func (r *ProfileRepo) UpdateTestimonial(ctx context.Context, t *domain.Testimonial) error {
	row := model.TestimonialFromDomain(*t)
	res := r.db.WithContext(ctx).
		Model(&model.Testimonial{}).
		Where("id = ?", t.ID).
		Omit(clause.Associations).
		Select("author_name", "author_title", "author_company", "author_url", "avatar_id",
			"quote", "rating", "related_project_id",
			"is_published", "featured", "sort_order", "received_at").
		Updates(&row)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// DeleteTestimonial removes a quote.
func (r *ProfileRepo) DeleteTestimonial(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Testimonial{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// ---------------------------------------------------------------------------
// social links, languages
// ---------------------------------------------------------------------------

// SocialLinks returns contact channels; visibleOnly is what public callers pass.
func (r *ProfileRepo) SocialLinks(ctx context.Context, visibleOnly bool) ([]domain.SocialLink, error) {
	q := r.db.WithContext(ctx)
	if visibleOnly {
		q = q.Where("is_visible")
	}

	var rows []model.SocialLink
	if err := q.Order("sort_order ASC").Find(&rows).Error; err != nil {
		return nil, translate(err)
	}
	out := make([]domain.SocialLink, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// UpsertSocialLink inserts or updates by platform.
//
// Keyed on platform rather than id because the platform is the natural key —
// there is exactly one GitHub link — and the seed command has to be idempotent.
func (r *ProfileRepo) UpsertSocialLink(ctx context.Context, l *domain.SocialLink) error {
	if l.ID == uuid.Nil {
		l.ID = domain.NewID()
	}
	row := model.SocialLinkFromDomain(*l)

	err := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "platform"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"label", "url", "handle", "icon", "is_primary", "is_visible", "sort_order",
			}),
		}).
		Create(&row).Error
	if err != nil {
		return translate(err)
	}
	return nil
}

// DeleteSocialLink removes a channel.
func (r *ProfileRepo) DeleteSocialLink(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.SocialLink{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}

// Languages returns spoken languages in display order.
func (r *ProfileRepo) Languages(ctx context.Context) ([]domain.Language, error) {
	var rows []model.Language
	if err := r.db.WithContext(ctx).
		Order("sort_order ASC").
		Find(&rows).Error; err != nil {
		return nil, translate(err)
	}
	out := make([]domain.Language, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ToDomain())
	}
	return out, nil
}

// UpsertLanguage inserts or updates by name.
func (r *ProfileRepo) UpsertLanguage(ctx context.Context, l *domain.Language) error {
	if l.ID == uuid.Nil {
		l.ID = domain.NewID()
	}
	row := model.LanguageFromDomain(*l)

	err := r.db.WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "name"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"code", "proficiency", "sort_order",
			}),
		}).
		Create(&row).Error
	if err != nil {
		return translate(err)
	}
	return nil
}

// DeleteLanguage removes a language.
func (r *ProfileRepo) DeleteLanguage(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Delete(&model.Language{}, "id = ?", id)
	if res.Error != nil {
		return translate(res.Error)
	}
	return notFoundIfEmpty(res.RowsAffected)
}
