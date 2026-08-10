package profile

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/cached"
)

/*
Admin writes for the nine profile resources.

Nine near-identical CRUD sets, and they are written out rather than abstracted.
An earlier draft of this file had a generic `upsert[T]` helper; it collapsed to
about the same number of lines, because the interesting part of each resource is
its VALIDATION, and that is different every time — a testimonial needs a quote and
a name, an education entry needs a start date and a coherent expected-end, a skill
needs a level in 1–5 or explicitly unset. A generic wrapper around nine different
validators is a wrapper around nothing.

What they do share is the invalidation, which is why every one of them ends at the
same helper.
*/

// ---------------------------------------------------------------------------
// skill groups and skills
// ---------------------------------------------------------------------------

// SkillGroupInput is a create or update.
type SkillGroupInput struct {
	Slug      string
	Name      string
	Icon      string
	SortOrder int
}

// CreateSkillGroup adds a group.
func (s *Service) CreateSkillGroup(ctx context.Context, in SkillGroupInput) (*domain.SkillGroup, error) {
	group, err := buildSkillGroup(domain.SkillGroup{}, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateSkillGroup(ctx, group); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return group, nil
}

// UpdateSkillGroup replaces a group's fields.
func (s *Service) UpdateSkillGroup(ctx context.Context, id uuid.UUID, in SkillGroupInput) (*domain.SkillGroup, error) {
	group, err := buildSkillGroup(domain.SkillGroup{ID: id}, in)
	if err != nil {
		return nil, err
	}
	group.ID = id
	if err := s.repo.UpdateSkillGroup(ctx, group); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return group, nil
}

// DeleteSkillGroup removes a group.
//
// The schema cascades its skills. That is the right behaviour — a skill with no
// group has nowhere to render — but it means this is a bigger delete than it
// looks, so the count goes in the log.
func (s *Service) DeleteSkillGroup(ctx context.Context, id uuid.UUID) error {
	// Counted before the delete, because afterwards there is nothing to count and
	// "how many skills did that just remove?" is the question an operator asks
	// immediately after pressing the button.
	skills, err := s.repo.Skills(ctx)
	if err != nil {
		return err
	}
	cascaded := 0
	for _, skill := range skills {
		if skill.GroupID == id {
			cascaded++
		}
	}

	if err := s.repo.DeleteSkillGroup(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	s.log.Info("skill group deleted",
		slog.String("id", id.String()),
		slog.Int("cascaded_skills", cascaded))
	return nil
}

func buildSkillGroup(base domain.SkillGroup, in SkillGroupInput) (*domain.SkillGroup, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "name", Message: "is required",
		})
	}
	slug := domain.Slugify(in.Slug)
	if slug == "" {
		slug = domain.Slugify(name)
	}
	if slug == "" {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "slug", Message: "could not be derived from the name",
		})
	}

	out := base
	out.Name = name
	out.Slug = slug
	out.Icon = strings.TrimSpace(in.Icon)
	out.SortOrder = in.SortOrder
	return &out, nil
}

// SkillInput is a create or update.
type SkillInput struct {
	GroupID         uuid.UUID
	Name            string
	Icon            string
	Level           int
	YearsExperience float32
	Featured        bool
	SortOrder       int
}

// CreateSkill adds a skill.
func (s *Service) CreateSkill(ctx context.Context, in SkillInput) (*domain.Skill, error) {
	skill, err := buildSkill(domain.Skill{}, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateSkill(ctx, skill); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return skill, nil
}

// UpdateSkill replaces a skill's fields.
func (s *Service) UpdateSkill(ctx context.Context, id uuid.UUID, in SkillInput) (*domain.Skill, error) {
	skill, err := buildSkill(domain.Skill{ID: id}, in)
	if err != nil {
		return nil, err
	}
	skill.ID = id
	if err := s.repo.UpdateSkill(ctx, skill); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return skill, nil
}

// DeleteSkill removes a skill.
func (s *Service) DeleteSkill(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.DeleteSkill(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

// ReorderSkills sets the display order.
//
// The ordering is global rather than per-group, matching the repository and the
// column: sort_order lives on the skill row, and the site renders groups in their
// own order with the skills inside each already sorted. A per-group API would
// suggest an independence the data does not have.
func (s *Service) ReorderSkills(ctx context.Context, orderedIDs []uuid.UUID) error {
	if err := checkOrdering(orderedIDs); err != nil {
		return err
	}
	if err := s.repo.ReorderSkills(ctx, orderedIDs); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func buildSkill(base domain.Skill, in SkillInput) (*domain.Skill, error) {
	var fields []domain.FieldError

	name := strings.TrimSpace(in.Name)
	if name == "" {
		fields = append(fields, domain.FieldError{Field: "name", Message: "is required"})
	}
	if in.GroupID == uuid.Nil {
		fields = append(fields, domain.FieldError{
			Field: "group_id", Message: "is required — a skill renders inside a group",
		})
	}
	// 0 is "do not render a meter", which is the honest option for a skill you
	// would rather not self-rate. 1–5 renders one. Anything else is a mistake.
	if in.Level < 0 || in.Level > 5 {
		fields = append(fields, domain.FieldError{
			Field: "level", Message: "must be 0 (unrated) or between 1 and 5",
		})
	}
	if in.YearsExperience < 0 || in.YearsExperience > 60 {
		fields = append(fields, domain.FieldError{
			Field: "years_experience", Message: "must be between 0 and 60",
		})
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	out := base
	out.GroupID = in.GroupID
	out.Name = name
	out.Icon = strings.TrimSpace(in.Icon)
	out.Level = in.Level
	out.YearsExperience = in.YearsExperience
	out.Featured = in.Featured
	out.SortOrder = in.SortOrder
	return &out, nil
}

// ---------------------------------------------------------------------------
// experiences
// ---------------------------------------------------------------------------

// ExperienceInput is a create or update.
type ExperienceInput struct {
	Company        string
	Title          string
	Location       string
	EmploymentType string
	Summary        string
	Highlights     []string
	TechStack      []string
	CompanyURL     string
	CompanyLogoID  *uuid.UUID
	StartedAt      time.Time
	EndedAt        *time.Time
	SortOrder      int
}

// CreateExperience adds a role.
func (s *Service) CreateExperience(ctx context.Context, in ExperienceInput) (*domain.Experience, error) {
	exp, err := buildExperience(domain.Experience{}, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateExperience(ctx, exp); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return exp, nil
}

// UpdateExperience replaces a role's fields.
func (s *Service) UpdateExperience(ctx context.Context, id uuid.UUID, in ExperienceInput) (*domain.Experience, error) {
	exp, err := buildExperience(domain.Experience{ID: id}, in)
	if err != nil {
		return nil, err
	}
	exp.ID = id
	if err := s.repo.UpdateExperience(ctx, exp); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return exp, nil
}

// DeleteExperience removes a role.
func (s *Service) DeleteExperience(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.DeleteExperience(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func buildExperience(base domain.Experience, in ExperienceInput) (*domain.Experience, error) {
	var fields []domain.FieldError

	company := strings.TrimSpace(in.Company)
	title := strings.TrimSpace(in.Title)
	if company == "" {
		fields = append(fields, domain.FieldError{Field: "company", Message: "is required"})
	}
	if title == "" {
		fields = append(fields, domain.FieldError{Field: "title", Message: "is required"})
	}
	if in.StartedAt.IsZero() {
		fields = append(fields, domain.FieldError{Field: "started_at", Message: "is required"})
	}
	if in.EndedAt != nil && in.EndedAt.Before(in.StartedAt) {
		fields = append(fields, domain.FieldError{
			Field: "ended_at", Message: "must not be before started_at",
		})
	}
	if err := validateURL(in.CompanyURL); err != nil {
		fields = append(fields, domain.FieldError{Field: "company_url", Message: err.Error()})
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	out := base
	out.Company = company
	out.Title = title
	out.Location = strings.TrimSpace(in.Location)
	out.EmploymentType = strings.TrimSpace(in.EmploymentType)
	out.Summary = strings.TrimSpace(in.Summary)
	out.Highlights = cleanStrings(in.Highlights)
	out.TechStack = cleanStrings(in.TechStack)
	out.CompanyURL = strings.TrimSpace(in.CompanyURL)
	out.CompanyLogoID = in.CompanyLogoID
	out.StartedAt = in.StartedAt
	out.EndedAt = in.EndedAt
	out.SortOrder = in.SortOrder
	return &out, nil
}

// ---------------------------------------------------------------------------
// timeline
// ---------------------------------------------------------------------------

// TimelineInput is a create or update.
type TimelineInput struct {
	Kind        domain.TimelineKind
	Title       string
	Subtitle    string
	Description string
	Icon        string
	URL         string
	OccurredAt  time.Time
	EndedAt     *time.Time
	IsMilestone bool
	SortOrder   int
}

// CreateTimelineEntry adds an entry.
func (s *Service) CreateTimelineEntry(ctx context.Context, in TimelineInput) (*domain.TimelineEntry, error) {
	entry, err := buildTimeline(domain.TimelineEntry{}, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateTimelineEntry(ctx, entry); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return entry, nil
}

// UpdateTimelineEntry replaces an entry's fields.
func (s *Service) UpdateTimelineEntry(ctx context.Context, id uuid.UUID, in TimelineInput) (*domain.TimelineEntry, error) {
	entry, err := buildTimeline(domain.TimelineEntry{ID: id}, in)
	if err != nil {
		return nil, err
	}
	entry.ID = id
	if err := s.repo.UpdateTimelineEntry(ctx, entry); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return entry, nil
}

// DeleteTimelineEntry removes an entry.
func (s *Service) DeleteTimelineEntry(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.DeleteTimelineEntry(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func buildTimeline(base domain.TimelineEntry, in TimelineInput) (*domain.TimelineEntry, error) {
	var fields []domain.FieldError

	title := strings.TrimSpace(in.Title)
	if title == "" {
		fields = append(fields, domain.FieldError{Field: "title", Message: "is required"})
	}
	if in.OccurredAt.IsZero() {
		fields = append(fields, domain.FieldError{Field: "occurred_at", Message: "is required"})
	}
	if !in.Kind.Valid() {
		fields = append(fields, domain.FieldError{
			Field: "kind", Message: "must be one of work, education, achievement, project, certificate",
		})
	}
	if in.EndedAt != nil && in.EndedAt.Before(in.OccurredAt) {
		fields = append(fields, domain.FieldError{
			Field: "ended_at", Message: "must not be before occurred_at",
		})
	}
	if err := validateURL(in.URL); err != nil {
		fields = append(fields, domain.FieldError{Field: "url", Message: err.Error()})
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	out := base
	out.Kind = in.Kind
	out.Title = title
	out.Subtitle = strings.TrimSpace(in.Subtitle)
	out.Description = strings.TrimSpace(in.Description)
	out.Icon = strings.TrimSpace(in.Icon)
	out.URL = strings.TrimSpace(in.URL)
	out.OccurredAt = in.OccurredAt
	out.EndedAt = in.EndedAt
	out.IsMilestone = in.IsMilestone
	out.SortOrder = in.SortOrder
	return &out, nil
}

// ---------------------------------------------------------------------------
// education
// ---------------------------------------------------------------------------

// EducationInput is a create or update.
type EducationInput struct {
	Institution string
	Degree      string
	Field       string
	Location    string
	Description string
	Grade       string
	StartedAt   time.Time
	EndedAt     *time.Time
	IsExpected  bool
	LogoID      *uuid.UUID
	SortOrder   int
}

// CreateEducation adds a qualification.
func (s *Service) CreateEducation(ctx context.Context, in EducationInput) (*domain.Education, error) {
	entry, err := buildEducation(domain.Education{}, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateEducation(ctx, entry); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return entry, nil
}

// UpdateEducation replaces a qualification's fields.
func (s *Service) UpdateEducation(ctx context.Context, id uuid.UUID, in EducationInput) (*domain.Education, error) {
	entry, err := buildEducation(domain.Education{ID: id}, in)
	if err != nil {
		return nil, err
	}
	entry.ID = id
	if err := s.repo.UpdateEducation(ctx, entry); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return entry, nil
}

// DeleteEducation removes a qualification.
func (s *Service) DeleteEducation(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.DeleteEducation(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func buildEducation(base domain.Education, in EducationInput) (*domain.Education, error) {
	var fields []domain.FieldError

	institution := strings.TrimSpace(in.Institution)
	if institution == "" {
		fields = append(fields, domain.FieldError{Field: "institution", Message: "is required"})
	}
	if in.StartedAt.IsZero() {
		fields = append(fields, domain.FieldError{Field: "started_at", Message: "is required"})
	}
	if in.EndedAt != nil && in.EndedAt.Before(in.StartedAt) {
		fields = append(fields, domain.FieldError{
			Field: "ended_at", Message: "must not be before started_at",
		})
	}
	// "Expected" with a date in the past is a contradiction the site would render
	// as "Expected 2020", which reads as an error to anybody looking at a CV.
	if in.IsExpected && in.EndedAt == nil {
		fields = append(fields, domain.FieldError{
			Field: "ended_at",
			Message: "is required when the qualification is expected — " +
				"the site renders it as \"expected <year>\"",
		})
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	out := base
	out.Institution = institution
	out.Degree = strings.TrimSpace(in.Degree)
	out.Field = strings.TrimSpace(in.Field)
	out.Location = strings.TrimSpace(in.Location)
	out.Description = strings.TrimSpace(in.Description)
	out.Grade = strings.TrimSpace(in.Grade)
	out.StartedAt = in.StartedAt
	out.EndedAt = in.EndedAt
	out.IsExpected = in.IsExpected
	out.LogoID = in.LogoID
	out.SortOrder = in.SortOrder
	return &out, nil
}

// ---------------------------------------------------------------------------
// certificates
// ---------------------------------------------------------------------------

// CertificateInput is a create or update.
type CertificateInput struct {
	Name          string
	Issuer        string
	Description   string
	CredentialID  string
	CredentialURL string
	IssuedAt      time.Time
	ExpiresAt     *time.Time
	ImageID       *uuid.UUID
	SortOrder     int
}

// CreateCertificate adds a credential.
func (s *Service) CreateCertificate(ctx context.Context, in CertificateInput) (*domain.Certificate, error) {
	cert, err := buildCertificate(domain.Certificate{}, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateCertificate(ctx, cert); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return cert, nil
}

// UpdateCertificate replaces a credential's fields.
func (s *Service) UpdateCertificate(ctx context.Context, id uuid.UUID, in CertificateInput) (*domain.Certificate, error) {
	cert, err := buildCertificate(domain.Certificate{ID: id}, in)
	if err != nil {
		return nil, err
	}
	cert.ID = id
	if err := s.repo.UpdateCertificate(ctx, cert); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return cert, nil
}

// DeleteCertificate removes a credential.
func (s *Service) DeleteCertificate(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.DeleteCertificate(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func buildCertificate(base domain.Certificate, in CertificateInput) (*domain.Certificate, error) {
	var fields []domain.FieldError

	name := strings.TrimSpace(in.Name)
	issuer := strings.TrimSpace(in.Issuer)
	if name == "" {
		fields = append(fields, domain.FieldError{Field: "name", Message: "is required"})
	}
	if issuer == "" {
		fields = append(fields, domain.FieldError{Field: "issuer", Message: "is required"})
	}
	if in.IssuedAt.IsZero() {
		fields = append(fields, domain.FieldError{Field: "issued_at", Message: "is required"})
	}
	if in.ExpiresAt != nil && in.ExpiresAt.Before(in.IssuedAt) {
		fields = append(fields, domain.FieldError{
			Field: "expires_at", Message: "must not be before issued_at",
		})
	}
	if err := validateURL(in.CredentialURL); err != nil {
		fields = append(fields, domain.FieldError{Field: "credential_url", Message: err.Error()})
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	out := base
	out.Name = name
	out.Issuer = issuer
	out.Description = strings.TrimSpace(in.Description)
	out.CredentialID = strings.TrimSpace(in.CredentialID)
	out.CredentialURL = strings.TrimSpace(in.CredentialURL)
	out.IssuedAt = in.IssuedAt
	out.ExpiresAt = in.ExpiresAt
	out.ImageID = in.ImageID
	out.SortOrder = in.SortOrder
	return &out, nil
}

// ---------------------------------------------------------------------------
// testimonials
// ---------------------------------------------------------------------------

// TestimonialInput is a create or update.
type TestimonialInput struct {
	AuthorName       string
	AuthorTitle      string
	AuthorCompany    string
	AuthorURL        string
	AvatarID         *uuid.UUID
	Quote            string
	Rating           int
	RelatedProjectID *uuid.UUID
	// IsPublished gates display, and defaults false. A quote is not shown until
	// somebody deliberately publishes it — the safe direction for a mistake when
	// the content is a named third party's words about you.
	IsPublished bool
	Featured    bool
	SortOrder   int
	// ReceivedAt is when the quote was GIVEN, not when the row was written. The
	// public list sorts on it, so a testimonial with none sorts last regardless
	// of how recent it actually is.
	ReceivedAt *time.Time
}

// CreateTestimonial adds a quote.
func (s *Service) CreateTestimonial(ctx context.Context, in TestimonialInput) (*domain.Testimonial, error) {
	t, err := buildTestimonial(domain.Testimonial{}, in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateTestimonial(ctx, t); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return t, nil
}

// UpdateTestimonial replaces a quote's fields.
func (s *Service) UpdateTestimonial(ctx context.Context, id uuid.UUID, in TestimonialInput) (*domain.Testimonial, error) {
	t, err := buildTestimonial(domain.Testimonial{ID: id}, in)
	if err != nil {
		return nil, err
	}
	t.ID = id
	if err := s.repo.UpdateTestimonial(ctx, t); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return t, nil
}

// DeleteTestimonial removes a quote.
func (s *Service) DeleteTestimonial(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.DeleteTestimonial(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

func buildTestimonial(base domain.Testimonial, in TestimonialInput) (*domain.Testimonial, error) {
	var fields []domain.FieldError

	author := strings.TrimSpace(in.AuthorName)
	quote := strings.TrimSpace(in.Quote)
	if author == "" {
		fields = append(fields, domain.FieldError{
			Field: "author_name", Message: "is required — an anonymous quote is not evidence",
		})
	}
	if quote == "" {
		fields = append(fields, domain.FieldError{Field: "quote", Message: "is required"})
	}
	if in.Rating < 0 || in.Rating > 5 {
		fields = append(fields, domain.FieldError{
			Field: "rating", Message: "must be 0 (no stars) or between 1 and 5",
		})
	}
	if err := validateURL(in.AuthorURL); err != nil {
		fields = append(fields, domain.FieldError{Field: "author_url", Message: err.Error()})
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	out := base
	out.AuthorName = author
	out.AuthorTitle = strings.TrimSpace(in.AuthorTitle)
	out.AuthorCompany = strings.TrimSpace(in.AuthorCompany)
	out.AuthorURL = strings.TrimSpace(in.AuthorURL)
	out.AvatarID = in.AvatarID
	out.Quote = quote
	out.Rating = in.Rating
	out.RelatedProjectID = in.RelatedProjectID
	out.IsPublished = in.IsPublished
	out.Featured = in.Featured
	out.SortOrder = in.SortOrder
	out.ReceivedAt = in.ReceivedAt
	return &out, nil
}

// ---------------------------------------------------------------------------
// social links and languages
// ---------------------------------------------------------------------------

// SocialLinkInput is an upsert. Keyed by platform, which is why there is no
// separate create and update: there is exactly one GitHub link.
type SocialLinkInput struct {
	Platform domain.SocialPlatform
	Label    string
	URL      string
	Handle   string
	Icon     string
	// IsPrimary promotes the link into the hero button row, as opposed to the
	// fuller list in the footer.
	IsPrimary bool
	IsVisible bool
	SortOrder int
}

// UpsertSocialLink adds or replaces a link.
func (s *Service) UpsertSocialLink(ctx context.Context, in SocialLinkInput) (*domain.SocialLink, error) {
	var fields []domain.FieldError

	platform := domain.SocialPlatform(strings.ToLower(strings.TrimSpace(string(in.Platform))))
	if !platform.Valid() {
		fields = append(fields, domain.FieldError{
			Field:   "platform",
			Message: "must be one of " + domain.SocialPlatformList(),
		})
	}

	url := strings.TrimSpace(in.URL)
	switch {
	case url == "":
		fields = append(fields, domain.FieldError{Field: "url", Message: "is required"})
	case platform == domain.SocialEmail:
		// mailto: and tel: are the two schemes that are legitimately not http,
		// and they are exactly the two the hero row renders as buttons. Sending
		// them through the http-only check would make the contact links
		// unconfigurable.
		if !strings.HasPrefix(strings.ToLower(url), "mailto:") {
			fields = append(fields, domain.FieldError{
				Field: "url", Message: "must be a mailto: URL for the email platform",
			})
		}
	case platform == domain.SocialPhone:
		if !strings.HasPrefix(strings.ToLower(url), "tel:") {
			fields = append(fields, domain.FieldError{
				Field: "url", Message: "must be a tel: URL for the phone platform",
			})
		}
	default:
		if err := validateURL(url); err != nil {
			fields = append(fields, domain.FieldError{Field: "url", Message: err.Error()})
		}
	}

	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	link := &domain.SocialLink{
		Platform:  platform,
		Label:     strings.TrimSpace(in.Label),
		URL:       url,
		Handle:    strings.TrimSpace(in.Handle),
		Icon:      strings.TrimSpace(in.Icon),
		IsPrimary: in.IsPrimary,
		IsVisible: in.IsVisible,
		SortOrder: in.SortOrder,
	}
	if err := s.repo.UpsertSocialLink(ctx, link); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return link, nil
}

// DeleteSocialLink removes a link.
func (s *Service) DeleteSocialLink(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.DeleteSocialLink(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

// LanguageInput is an upsert, keyed by name.
type LanguageInput struct {
	Name string
	Code string
	// Proficiency is free text — "Native", "C1", "B2". Not an enum, because CEFR
	// levels and words like "Native" coexist on real résumés and forcing one
	// vocabulary would lose information the other carries.
	Proficiency string
	SortOrder   int
}

// UpsertLanguage adds or replaces a language.
func (s *Service) UpsertLanguage(ctx context.Context, in LanguageInput) (*domain.Language, error) {
	var fields []domain.FieldError

	name := strings.TrimSpace(in.Name)
	if name == "" {
		fields = append(fields, domain.FieldError{Field: "name", Message: "is required"})
	}
	if strings.TrimSpace(in.Proficiency) == "" {
		fields = append(fields, domain.FieldError{
			Field: "proficiency", Message: `is required — e.g. "Native", "C1", "B2"`,
		})
	}
	if len(fields) > 0 {
		return nil, domain.NewValidationError(fields...)
	}

	lang := &domain.Language{
		Name:        name,
		Code:        strings.TrimSpace(in.Code),
		Proficiency: strings.TrimSpace(in.Proficiency),
		SortOrder:   in.SortOrder,
	}
	if err := s.repo.UpsertLanguage(ctx, lang); err != nil {
		return nil, err
	}
	s.invalidate(ctx)
	return lang, nil
}

// DeleteLanguage removes a language.
func (s *Service) DeleteLanguage(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.DeleteLanguage(ctx, id); err != nil {
		return err
	}
	s.invalidate(ctx)
	return nil
}

// ---------------------------------------------------------------------------
// shared
// ---------------------------------------------------------------------------

// invalidate bumps the profile and stats families.
//
// Stats as well: the statistics band prints years of experience, which is derived
// from the experience rows. Editing a start date without bumping stats leaves that
// number wrong for the whole TTL.
func (s *Service) invalidate(ctx context.Context) {
	cached.Invalidate(ctx, s.cache, s.log, cached.ResourceProfile, cached.ResourceStats)
}

func checkOrdering(ids []uuid.UUID) error {
	if len(ids) == 0 {
		return domain.NewValidationError(domain.FieldError{
			Field: "ids", Message: "must not be empty",
		})
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return domain.NewValidationError(domain.FieldError{
				Field: "ids", Message: "contains a duplicate: " + id.String(),
			})
		}
		seen[id] = true
	}
	return nil
}

// validateURL rejects anything that is not an absolute http(s) URL.
//
// The scheme check is the point: a stored `javascript:` URL rendered into an href
// is stored XSS, arriving through the most trusted path on the site — a field an
// administrator typed.
func validateURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	lower := strings.ToLower(raw)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return errors.New("must be an absolute http:// or https:// URL")
	}
	if len(raw) > maxURLLen {
		return fmt.Errorf("must be at most %d characters", maxURLLen)
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return errors.New("must not contain whitespace")
	}
	return nil
}

const maxURLLen = 500

func cleanStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
