package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// ---------------------------------------------------------------------------
// skill_groups / skills
// ---------------------------------------------------------------------------

// SkillGroup is the skill_groups row.
type SkillGroup struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	Slug      string    `gorm:"column:slug"`
	Name      string    `gorm:"column:name"`
	Icon      string    `gorm:"column:icon"`
	SortOrder int       `gorm:"column:sort_order"`
	Skills    []Skill   `gorm:"foreignKey:GroupID;references:ID"`
	Timestamps
}

func (SkillGroup) TableName() string { return "skill_groups" }

// ToDomain converts the row to a domain entity.
func (g SkillGroup) ToDomain() domain.SkillGroup {
	out := domain.SkillGroup{
		ID:        g.ID,
		Slug:      g.Slug,
		Name:      g.Name,
		Icon:      g.Icon,
		SortOrder: g.SortOrder,
		Timestamps: domain.Timestamps{
			CreatedAt: g.CreatedAt,
			UpdatedAt: g.UpdatedAt,
		},
	}
	if len(g.Skills) > 0 {
		out.Skills = make([]domain.Skill, 0, len(g.Skills))
		for _, s := range g.Skills {
			out.Skills = append(out.Skills, s.ToDomain())
		}
	}
	return out
}

// SkillGroupFromDomain converts a domain entity to a row.
func SkillGroupFromDomain(g domain.SkillGroup) SkillGroup {
	return SkillGroup{
		ID:        g.ID,
		Slug:      g.Slug,
		Name:      g.Name,
		Icon:      g.Icon,
		SortOrder: g.SortOrder,
	}
}

// Skill is the skills row.
type Skill struct {
	ID              uuid.UUID `gorm:"column:id;primaryKey"`
	GroupID         uuid.UUID `gorm:"column:group_id"`
	Name            string    `gorm:"column:name"`
	Icon            string    `gorm:"column:icon"`
	Level           int       `gorm:"column:level"`
	YearsExperience float32   `gorm:"column:years_experience"`
	Featured        bool      `gorm:"column:featured"`
	SortOrder       int       `gorm:"column:sort_order"`
	Timestamps
}

func (Skill) TableName() string { return "skills" }

// ToDomain converts the row to a domain entity.
func (s Skill) ToDomain() domain.Skill {
	return domain.Skill{
		ID:              s.ID,
		GroupID:         s.GroupID,
		Name:            s.Name,
		Icon:            s.Icon,
		Level:           s.Level,
		YearsExperience: s.YearsExperience,
		Featured:        s.Featured,
		SortOrder:       s.SortOrder,
		Timestamps: domain.Timestamps{
			CreatedAt: s.CreatedAt,
			UpdatedAt: s.UpdatedAt,
		},
	}
}

// SkillFromDomain converts a domain entity to a row.
func SkillFromDomain(s domain.Skill) Skill {
	return Skill{
		ID:              s.ID,
		GroupID:         s.GroupID,
		Name:            s.Name,
		Icon:            s.Icon,
		Level:           s.Level,
		YearsExperience: s.YearsExperience,
		Featured:        s.Featured,
		SortOrder:       s.SortOrder,
	}
}

// ---------------------------------------------------------------------------
// experiences
// ---------------------------------------------------------------------------

// Experience is the experiences row.
type Experience struct {
	ID             uuid.UUID `gorm:"column:id;primaryKey"`
	Company        string    `gorm:"column:company"`
	Title          string    `gorm:"column:title"`
	Location       string    `gorm:"column:location"`
	EmploymentType string    `gorm:"column:employment_type"`

	Summary    string    `gorm:"column:summary"`
	Highlights TextArray `gorm:"column:highlights;type:text[]"`
	TechStack  TextArray `gorm:"column:tech_stack;type:text[]"`

	CompanyURL    string     `gorm:"column:company_url"`
	CompanyLogoID *uuid.UUID `gorm:"column:company_logo_id"`
	CompanyLogo   *Media     `gorm:"foreignKey:CompanyLogoID;references:ID"`

	StartedAt time.Time  `gorm:"column:started_at"`
	EndedAt   *time.Time `gorm:"column:ended_at"`
	SortOrder int        `gorm:"column:sort_order"`

	Timestamps
}

func (Experience) TableName() string { return "experiences" }

// ToDomain converts the row to a domain entity.
func (e Experience) ToDomain() domain.Experience {
	out := domain.Experience{
		ID:             e.ID,
		Company:        e.Company,
		Title:          e.Title,
		Location:       e.Location,
		EmploymentType: e.EmploymentType,
		Summary:        e.Summary,
		Highlights:     []string(e.Highlights),
		TechStack:      []string(e.TechStack),
		CompanyURL:     e.CompanyURL,
		CompanyLogoID:  e.CompanyLogoID,
		StartedAt:      e.StartedAt,
		EndedAt:        e.EndedAt,
		SortOrder:      e.SortOrder,
		Timestamps: domain.Timestamps{
			CreatedAt: e.CreatedAt,
			UpdatedAt: e.UpdatedAt,
		},
	}
	if e.CompanyLogo != nil {
		m := e.CompanyLogo.ToDomain()
		out.CompanyLogo = &m
	}
	return out
}

// ExperienceFromDomain converts a domain entity to a row.
func ExperienceFromDomain(e domain.Experience) Experience {
	return Experience{
		ID:             e.ID,
		Company:        e.Company,
		Title:          e.Title,
		Location:       e.Location,
		EmploymentType: e.EmploymentType,
		Summary:        e.Summary,
		Highlights:     TextArray(e.Highlights),
		TechStack:      TextArray(e.TechStack),
		CompanyURL:     e.CompanyURL,
		CompanyLogoID:  e.CompanyLogoID,
		StartedAt:      e.StartedAt,
		EndedAt:        e.EndedAt,
		SortOrder:      e.SortOrder,
	}
}

// ---------------------------------------------------------------------------
// timeline
// ---------------------------------------------------------------------------

// TimelineEntry is the timeline row.
type TimelineEntry struct {
	ID          uuid.UUID `gorm:"column:id;primaryKey"`
	Kind        string    `gorm:"column:kind"`
	Title       string    `gorm:"column:title"`
	Subtitle    string    `gorm:"column:subtitle"`
	Description string    `gorm:"column:description"`
	Icon        string    `gorm:"column:icon"`
	URL         string    `gorm:"column:url"`

	OccurredAt  time.Time  `gorm:"column:occurred_at"`
	EndedAt     *time.Time `gorm:"column:ended_at"`
	IsMilestone bool       `gorm:"column:is_milestone"`
	SortOrder   int        `gorm:"column:sort_order"`

	Timestamps
}

func (TimelineEntry) TableName() string { return "timeline" }

// ToDomain converts the row to a domain entity.
func (t TimelineEntry) ToDomain() domain.TimelineEntry {
	return domain.TimelineEntry{
		ID:          t.ID,
		Kind:        domain.TimelineKind(t.Kind),
		Title:       t.Title,
		Subtitle:    t.Subtitle,
		Description: t.Description,
		Icon:        t.Icon,
		URL:         t.URL,
		OccurredAt:  t.OccurredAt,
		EndedAt:     t.EndedAt,
		IsMilestone: t.IsMilestone,
		SortOrder:   t.SortOrder,
		Timestamps: domain.Timestamps{
			CreatedAt: t.CreatedAt,
			UpdatedAt: t.UpdatedAt,
		},
	}
}

// TimelineEntryFromDomain converts a domain entity to a row.
func TimelineEntryFromDomain(t domain.TimelineEntry) TimelineEntry {
	return TimelineEntry{
		ID:          t.ID,
		Kind:        string(t.Kind),
		Title:       t.Title,
		Subtitle:    t.Subtitle,
		Description: t.Description,
		Icon:        t.Icon,
		URL:         t.URL,
		OccurredAt:  t.OccurredAt,
		EndedAt:     t.EndedAt,
		IsMilestone: t.IsMilestone,
		SortOrder:   t.SortOrder,
	}
}

// ---------------------------------------------------------------------------
// education
// ---------------------------------------------------------------------------

// Education is the education row.
type Education struct {
	ID          uuid.UUID `gorm:"column:id;primaryKey"`
	Institution string    `gorm:"column:institution"`
	Degree      string    `gorm:"column:degree"`
	Field       string    `gorm:"column:field"`
	Location    string    `gorm:"column:location"`
	Description string    `gorm:"column:description"`
	Grade       string    `gorm:"column:grade"`

	StartedAt  time.Time  `gorm:"column:started_at"`
	EndedAt    *time.Time `gorm:"column:ended_at"`
	IsExpected bool       `gorm:"column:is_expected"`

	LogoID    *uuid.UUID `gorm:"column:logo_id"`
	Logo      *Media     `gorm:"foreignKey:LogoID;references:ID"`
	SortOrder int        `gorm:"column:sort_order"`

	Timestamps
}

func (Education) TableName() string { return "education" }

// ToDomain converts the row to a domain entity.
func (e Education) ToDomain() domain.Education {
	out := domain.Education{
		ID:          e.ID,
		Institution: e.Institution,
		Degree:      e.Degree,
		Field:       e.Field,
		Location:    e.Location,
		Description: e.Description,
		Grade:       e.Grade,
		StartedAt:   e.StartedAt,
		EndedAt:     e.EndedAt,
		IsExpected:  e.IsExpected,
		LogoID:      e.LogoID,
		SortOrder:   e.SortOrder,
		Timestamps: domain.Timestamps{
			CreatedAt: e.CreatedAt,
			UpdatedAt: e.UpdatedAt,
		},
	}
	if e.Logo != nil {
		m := e.Logo.ToDomain()
		out.Logo = &m
	}
	return out
}

// EducationFromDomain converts a domain entity to a row.
func EducationFromDomain(e domain.Education) Education {
	return Education{
		ID:          e.ID,
		Institution: e.Institution,
		Degree:      e.Degree,
		Field:       e.Field,
		Location:    e.Location,
		Description: e.Description,
		Grade:       e.Grade,
		StartedAt:   e.StartedAt,
		EndedAt:     e.EndedAt,
		IsExpected:  e.IsExpected,
		LogoID:      e.LogoID,
		SortOrder:   e.SortOrder,
	}
}

// ---------------------------------------------------------------------------
// certificates
// ---------------------------------------------------------------------------

// Certificate is the certificates row. Expected to be empty until real
// credentials are added — see the migration comment.
type Certificate struct {
	ID            uuid.UUID `gorm:"column:id;primaryKey"`
	Name          string    `gorm:"column:name"`
	Issuer        string    `gorm:"column:issuer"`
	Description   string    `gorm:"column:description"`
	CredentialID  string    `gorm:"column:credential_id"`
	CredentialURL string    `gorm:"column:credential_url"`

	IssuedAt  time.Time  `gorm:"column:issued_at"`
	ExpiresAt *time.Time `gorm:"column:expires_at"`

	ImageID   *uuid.UUID `gorm:"column:image_id"`
	Image     *Media     `gorm:"foreignKey:ImageID;references:ID"`
	SortOrder int        `gorm:"column:sort_order"`

	Timestamps
}

func (Certificate) TableName() string { return "certificates" }

// ToDomain converts the row to a domain entity.
func (c Certificate) ToDomain() domain.Certificate {
	out := domain.Certificate{
		ID:            c.ID,
		Name:          c.Name,
		Issuer:        c.Issuer,
		Description:   c.Description,
		CredentialID:  c.CredentialID,
		CredentialURL: c.CredentialURL,
		IssuedAt:      c.IssuedAt,
		ExpiresAt:     c.ExpiresAt,
		ImageID:       c.ImageID,
		SortOrder:     c.SortOrder,
		Timestamps: domain.Timestamps{
			CreatedAt: c.CreatedAt,
			UpdatedAt: c.UpdatedAt,
		},
	}
	if c.Image != nil {
		m := c.Image.ToDomain()
		out.Image = &m
	}
	return out
}

// CertificateFromDomain converts a domain entity to a row.
func CertificateFromDomain(c domain.Certificate) Certificate {
	return Certificate{
		ID:            c.ID,
		Name:          c.Name,
		Issuer:        c.Issuer,
		Description:   c.Description,
		CredentialID:  c.CredentialID,
		CredentialURL: c.CredentialURL,
		IssuedAt:      c.IssuedAt,
		ExpiresAt:     c.ExpiresAt,
		ImageID:       c.ImageID,
		SortOrder:     c.SortOrder,
	}
}

// ---------------------------------------------------------------------------
// testimonials
// ---------------------------------------------------------------------------

// Testimonial is the testimonials row. Also expected to be empty — a fabricated
// quote attributes words to a real person who never said them.
type Testimonial struct {
	ID            uuid.UUID  `gorm:"column:id;primaryKey"`
	AuthorName    string     `gorm:"column:author_name"`
	AuthorTitle   string     `gorm:"column:author_title"`
	AuthorCompany string     `gorm:"column:author_company"`
	AuthorURL     string     `gorm:"column:author_url"`
	AvatarID      *uuid.UUID `gorm:"column:avatar_id"`
	Avatar        *Media     `gorm:"foreignKey:AvatarID;references:ID"`

	Quote  string `gorm:"column:quote"`
	Rating int    `gorm:"column:rating"`

	RelatedProjectID *uuid.UUID `gorm:"column:related_project_id"`

	IsPublished bool       `gorm:"column:is_published"`
	Featured    bool       `gorm:"column:featured"`
	SortOrder   int        `gorm:"column:sort_order"`
	ReceivedAt  *time.Time `gorm:"column:received_at"`

	Timestamps
}

func (Testimonial) TableName() string { return "testimonials" }

// ToDomain converts the row to a domain entity.
func (t Testimonial) ToDomain() domain.Testimonial {
	out := domain.Testimonial{
		ID:               t.ID,
		AuthorName:       t.AuthorName,
		AuthorTitle:      t.AuthorTitle,
		AuthorCompany:    t.AuthorCompany,
		AuthorURL:        t.AuthorURL,
		AvatarID:         t.AvatarID,
		Quote:            t.Quote,
		Rating:           t.Rating,
		RelatedProjectID: t.RelatedProjectID,
		IsPublished:      t.IsPublished,
		Featured:         t.Featured,
		SortOrder:        t.SortOrder,
		ReceivedAt:       t.ReceivedAt,
		Timestamps: domain.Timestamps{
			CreatedAt: t.CreatedAt,
			UpdatedAt: t.UpdatedAt,
		},
	}
	if t.Avatar != nil {
		m := t.Avatar.ToDomain()
		out.Avatar = &m
	}
	return out
}

// TestimonialFromDomain converts a domain entity to a row.
func TestimonialFromDomain(t domain.Testimonial) Testimonial {
	return Testimonial{
		ID:               t.ID,
		AuthorName:       t.AuthorName,
		AuthorTitle:      t.AuthorTitle,
		AuthorCompany:    t.AuthorCompany,
		AuthorURL:        t.AuthorURL,
		AvatarID:         t.AvatarID,
		Quote:            t.Quote,
		Rating:           t.Rating,
		RelatedProjectID: t.RelatedProjectID,
		IsPublished:      t.IsPublished,
		Featured:         t.Featured,
		SortOrder:        t.SortOrder,
		ReceivedAt:       t.ReceivedAt,
	}
}

// ---------------------------------------------------------------------------
// social_links / languages
// ---------------------------------------------------------------------------

// SocialLink is the social_links row.
type SocialLink struct {
	ID        uuid.UUID `gorm:"column:id;primaryKey"`
	Platform  string    `gorm:"column:platform"`
	Label     string    `gorm:"column:label"`
	URL       string    `gorm:"column:url"`
	Handle    string    `gorm:"column:handle"`
	Icon      string    `gorm:"column:icon"`
	IsPrimary bool      `gorm:"column:is_primary"`
	IsVisible bool      `gorm:"column:is_visible"`
	SortOrder int       `gorm:"column:sort_order"`
	Timestamps
}

func (SocialLink) TableName() string { return "social_links" }

// ToDomain converts the row to a domain entity.
func (l SocialLink) ToDomain() domain.SocialLink {
	return domain.SocialLink{
		ID:        l.ID,
		Platform:  domain.SocialPlatform(l.Platform),
		Label:     l.Label,
		URL:       l.URL,
		Handle:    l.Handle,
		Icon:      l.Icon,
		IsPrimary: l.IsPrimary,
		IsVisible: l.IsVisible,
		SortOrder: l.SortOrder,
		Timestamps: domain.Timestamps{
			CreatedAt: l.CreatedAt,
			UpdatedAt: l.UpdatedAt,
		},
	}
}

// SocialLinkFromDomain converts a domain entity to a row.
func SocialLinkFromDomain(l domain.SocialLink) SocialLink {
	return SocialLink{
		ID:        l.ID,
		Platform:  string(l.Platform),
		Label:     l.Label,
		URL:       l.URL,
		Handle:    l.Handle,
		Icon:      l.Icon,
		IsPrimary: l.IsPrimary,
		IsVisible: l.IsVisible,
		SortOrder: l.SortOrder,
	}
}

// Language is the languages row.
type Language struct {
	ID          uuid.UUID `gorm:"column:id;primaryKey"`
	Name        string    `gorm:"column:name"`
	Code        string    `gorm:"column:code"`
	Proficiency string    `gorm:"column:proficiency"`
	SortOrder   int       `gorm:"column:sort_order"`
	Timestamps
}

func (Language) TableName() string { return "languages" }

// ToDomain converts the row to a domain entity.
func (l Language) ToDomain() domain.Language {
	return domain.Language{
		ID:          l.ID,
		Name:        l.Name,
		Code:        l.Code,
		Proficiency: l.Proficiency,
		SortOrder:   l.SortOrder,
		Timestamps: domain.Timestamps{
			CreatedAt: l.CreatedAt,
			UpdatedAt: l.UpdatedAt,
		},
	}
}

// LanguageFromDomain converts a domain entity to a row.
func LanguageFromDomain(l domain.Language) Language {
	return Language{
		ID:          l.ID,
		Name:        l.Name,
		Code:        l.Code,
		Proficiency: l.Proficiency,
		SortOrder:   l.SortOrder,
	}
}
