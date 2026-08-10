package dto

import (
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/profile"
)

// SkillGroup is a labelled cluster of skills.
type SkillGroup struct {
	ID     string  `json:"id"`
	Slug   string  `json:"slug"`
	Name   string  `json:"name"`
	Icon   string  `json:"icon,omitempty"`
	Skills []Skill `json:"skills"`
}

// Skill is one technology.
type Skill struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon,omitempty"`
	// Level is 0–5. Zero means "do not render a meter", which is the honest option
	// for a skill nobody wants to self-rate on a public page.
	Level int `json:"level"`
	// Years is omitted when zero rather than rendered as "0 years", which would
	// read as a claim rather than an absence.
	Years    float32 `json:"years,omitempty"`
	Featured bool    `json:"featured"`
}

// Experience is one employment entry.
type Experience struct {
	ID             string `json:"id"`
	Company        string `json:"company"`
	Title          string `json:"title"`
	Location       string `json:"location,omitempty"`
	EmploymentType string `json:"employment_type,omitempty"`

	Summary    string   `json:"summary,omitempty"`
	Highlights []string `json:"highlights"`
	TechStack  []string `json:"tech_stack"`

	CompanyURL  string `json:"company_url,omitempty"`
	CompanyLogo *Media `json:"company_logo"`

	StartedAt Date  `json:"started_at"`
	EndedAt   *Date `json:"ended_at"`
	Current   bool  `json:"current"`
	// DurationMonths is computed server-side against a single clock. Computed in
	// the browser it would vary with the visitor's device clock and timezone, so
	// two people could see different tenures for the same role.
	DurationMonths int `json:"duration_months"`
}

// Education is one qualification.
type Education struct {
	ID          string `json:"id"`
	Institution string `json:"institution"`
	Degree      string `json:"degree,omitempty"`
	Field       string `json:"field,omitempty"`
	Location    string `json:"location,omitempty"`
	Description string `json:"description,omitempty"`
	Grade       string `json:"grade,omitempty"`

	StartedAt Date  `json:"started_at"`
	EndedAt   *Date `json:"ended_at"`
	// Expected distinguishes "graduated 2027" from "expected 2027". Conflating
	// them would claim a degree that has not been awarded.
	Expected bool   `json:"expected"`
	Logo     *Media `json:"logo"`
}

// Certificate is a credential. This list is empty until real ones exist.
type Certificate struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Issuer        string `json:"issuer"`
	Description   string `json:"description,omitempty"`
	CredentialID  string `json:"credential_id,omitempty"`
	CredentialURL string `json:"credential_url,omitempty"`
	IssuedAt      Date   `json:"issued_at"`
	ExpiresAt     *Date  `json:"expires_at"`
	Expired       bool   `json:"expired"`
	Image         *Media `json:"image"`
}

// Testimonial is a quote. Also empty until a genuine one exists.
type Testimonial struct {
	ID            string `json:"id"`
	AuthorName    string `json:"author_name"`
	AuthorTitle   string `json:"author_title,omitempty"`
	AuthorCompany string `json:"author_company,omitempty"`
	AuthorURL     string `json:"author_url,omitempty"`
	Avatar        *Media `json:"avatar"`
	Quote         string `json:"quote"`
	Rating        int    `json:"rating"`
	ReceivedAt    *Date  `json:"received_at"`
	Featured      bool   `json:"featured"`
}

// TimelineEntry is one point on the career timeline.
type TimelineEntry struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle,omitempty"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	URL         string `json:"url,omitempty"`
	OccurredAt  Date   `json:"occurred_at"`
	EndedAt     *Date  `json:"ended_at"`
	Milestone   bool   `json:"milestone"`
}

// Language is a spoken language.
type Language struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Code        string `json:"code,omitempty"`
	Proficiency string `json:"proficiency,omitempty"`
}

// SocialLink is a contact channel.
type SocialLink struct {
	ID       string `json:"id"`
	Platform string `json:"platform"`
	Label    string `json:"label,omitempty"`
	URL      string `json:"url"`
	Handle   string `json:"handle,omitempty"`
	Icon     string `json:"icon,omitempty"`
	Primary  bool   `json:"primary"`
}

// Profile is the aggregate the /about and /resume pages render.
type Profile struct {
	SkillGroups  []SkillGroup      `json:"skill_groups"`
	Experiences  []Experience      `json:"experiences"`
	Education    []Education       `json:"education"`
	Certificates []Certificate     `json:"certificates"`
	Testimonials []Testimonial     `json:"testimonials"`
	Languages    []Language        `json:"languages"`
	SocialLinks  []SocialLink      `json:"social_links"`
	Timeline     []TimelineEntry   `json:"timeline"`
	Settings     map[string]string `json:"settings"`
}

// Stats is the landing page's counter row.
type Stats struct {
	// YearsExperience is the union of employment intervals, not their sum. Two of
	// the roles overlap, and summing would overstate experience by years.
	YearsExperience float32 `json:"years_experience"`
	ProjectCount    int64   `json:"project_count"`
	CompanyCount    int     `json:"company_count"`
	TechCount       int     `json:"tech_count"`
}

// ProfileFrom maps the use-case aggregate to the wire shape.
//
// The instant is passed in rather than read here, so every duration in the response
// is measured against one moment. Calling time.Now() per entry would let a request
// that straddles midnight report inconsistent tenures within a single payload.
func ProfileFrom(p *profile.Profile, mediaBaseURL string, now time.Time) Profile {
	out := Profile{
		SkillGroups:  make([]SkillGroup, 0, len(p.SkillGroups)),
		Experiences:  make([]Experience, 0, len(p.Experiences)),
		Education:    make([]Education, 0, len(p.Education)),
		Certificates: make([]Certificate, 0, len(p.Certificates)),
		Testimonials: make([]Testimonial, 0, len(p.Testimonials)),
		Languages:    make([]Language, 0, len(p.Languages)),
		SocialLinks:  make([]SocialLink, 0, len(p.SocialLinks)),
		Timeline:     make([]TimelineEntry, 0, len(p.Timeline)),
		Settings:     p.Settings,
	}
	if out.Settings == nil {
		out.Settings = map[string]string{}
	}

	for _, g := range p.SkillGroups {
		out.SkillGroups = append(out.SkillGroups, SkillGroupFrom(g))
	}
	for _, e := range p.Experiences {
		out.Experiences = append(out.Experiences, experienceFrom(e, mediaBaseURL, now))
	}
	for _, e := range p.Education {
		out.Education = append(out.Education, educationFrom(e, mediaBaseURL))
	}
	for _, c := range p.Certificates {
		out.Certificates = append(out.Certificates, certificateFrom(c, mediaBaseURL, now))
	}
	for _, t := range p.Testimonials {
		out.Testimonials = append(out.Testimonials, testimonialFrom(t, mediaBaseURL))
	}
	for _, l := range p.Languages {
		out.Languages = append(out.Languages, LanguageFrom(l))
	}
	for _, l := range p.SocialLinks {
		out.SocialLinks = append(out.SocialLinks, SocialLinkFrom(l))
	}
	for _, t := range p.Timeline {
		out.Timeline = append(out.Timeline, TimelineEntryFrom(t))
	}

	return out
}

/*
Per-entity mappers.

Extracted from ProfileFrom rather than duplicated for it: the admin writes return
a single entity after a save, and the public profile returns all of them at once.
Two implementations of the same mapping would drift the moment a field is added
to one and not the other — and the drift is invisible until somebody notices the
admin showing a value the site does not.

The four that take mediaBaseURL or `now` are unexported, because the admin
variants below supply those from the handler. The rest need neither and are
exported directly.
*/

// SkillGroupFrom maps a skill group and its skills.
func SkillGroupFrom(g domain.SkillGroup) SkillGroup {
	group := SkillGroup{
		ID:     g.ID.String(),
		Slug:   g.Slug,
		Name:   g.Name,
		Icon:   g.Icon,
		Skills: make([]Skill, 0, len(g.Skills)),
	}
	for _, s := range g.Skills {
		group.Skills = append(group.Skills, SkillFrom(s))
	}
	return group
}

// SkillFrom maps one skill.
func SkillFrom(s domain.Skill) Skill {
	return Skill{
		ID:       s.ID.String(),
		Name:     s.Name,
		Icon:     s.Icon,
		Level:    s.Level,
		Years:    s.YearsExperience,
		Featured: s.Featured,
	}
}

func experienceFrom(e domain.Experience, mediaBaseURL string, now time.Time) Experience {
	return Experience{
		ID:             e.ID.String(),
		Company:        e.Company,
		Title:          e.Title,
		Location:       e.Location,
		EmploymentType: e.EmploymentType,
		Summary:        e.Summary,
		Highlights:     nonNilStrings(e.Highlights),
		TechStack:      nonNilStrings(e.TechStack),
		CompanyURL:     e.CompanyURL,
		CompanyLogo:    MediaFrom(e.CompanyLogo, mediaBaseURL),
		StartedAt:      DateFrom(e.StartedAt),
		EndedAt:        DatePtrFrom(e.EndedAt),
		Current:        e.IsCurrent(),
		DurationMonths: e.DurationMonths(now),
	}
}

// ExperienceFrom maps one role for an admin write response.
//
// No media base URL and no clock: a freshly-saved row has no preloaded logo to
// resolve, and the derived duration is recomputed on the next profile read. The
// form needs the saved values back, not the rendering the public page performs.
func ExperienceFrom(e domain.Experience) Experience {
	return experienceFrom(e, "", time.Time{})
}

func educationFrom(e domain.Education, mediaBaseURL string) Education {
	return Education{
		ID:          e.ID.String(),
		Institution: e.Institution,
		Degree:      e.Degree,
		Field:       e.Field,
		Location:    e.Location,
		Description: e.Description,
		Grade:       e.Grade,
		StartedAt:   DateFrom(e.StartedAt),
		EndedAt:     DatePtrFrom(e.EndedAt),
		Expected:    e.IsExpected,
		Logo:        MediaFrom(e.Logo, mediaBaseURL),
	}
}

// EducationFrom maps one qualification for an admin write response.
func EducationFrom(e domain.Education) Education { return educationFrom(e, "") }

func certificateFrom(c domain.Certificate, mediaBaseURL string, now time.Time) Certificate {
	return Certificate{
		ID:            c.ID.String(),
		Name:          c.Name,
		Issuer:        c.Issuer,
		Description:   c.Description,
		CredentialID:  c.CredentialID,
		CredentialURL: c.CredentialURL,
		IssuedAt:      DateFrom(c.IssuedAt),
		ExpiresAt:     DatePtrFrom(c.ExpiresAt),
		Expired:       c.IsExpired(now),
		Image:         MediaFrom(c.Image, mediaBaseURL),
	}
}

// CertificateFrom maps one credential for an admin write response.
func CertificateFrom(c domain.Certificate) Certificate {
	return certificateFrom(c, "", time.Time{})
}

func testimonialFrom(t domain.Testimonial, mediaBaseURL string) Testimonial {
	return Testimonial{
		ID:            t.ID.String(),
		AuthorName:    t.AuthorName,
		AuthorTitle:   t.AuthorTitle,
		AuthorCompany: t.AuthorCompany,
		AuthorURL:     t.AuthorURL,
		Avatar:        MediaFrom(t.Avatar, mediaBaseURL),
		Quote:         t.Quote,
		Rating:        t.Rating,
		ReceivedAt:    DatePtrFrom(t.ReceivedAt),
		Featured:      t.Featured,
	}
}

// TestimonialFrom maps one quote for an admin write response.
func TestimonialFrom(t domain.Testimonial) Testimonial { return testimonialFrom(t, "") }

// LanguageFrom maps one language.
func LanguageFrom(l domain.Language) Language {
	return Language{
		ID:          l.ID.String(),
		Name:        l.Name,
		Code:        l.Code,
		Proficiency: l.Proficiency,
	}
}

// SocialLinkFrom maps one social link.
func SocialLinkFrom(l domain.SocialLink) SocialLink {
	return SocialLink{
		ID:       l.ID.String(),
		Platform: string(l.Platform),
		Label:    l.Label,
		URL:      l.URL,
		Handle:   l.Handle,
		Icon:     l.Icon,
		Primary:  l.IsPrimary,
	}
}

// TimelineEntryFrom maps one timeline entry.
func TimelineEntryFrom(t domain.TimelineEntry) TimelineEntry {
	return TimelineEntry{
		ID:          t.ID.String(),
		Kind:        string(t.Kind),
		Title:       t.Title,
		Subtitle:    t.Subtitle,
		Description: t.Description,
		Icon:        t.Icon,
		URL:         t.URL,
		OccurredAt:  DateFrom(t.OccurredAt),
		EndedAt:     DatePtrFrom(t.EndedAt),
		Milestone:   t.IsMilestone,
	}
}

// StatsFrom maps the use-case stats.
func StatsFrom(s *profile.Stats) Stats {
	return Stats{
		YearsExperience: s.YearsExperience,
		ProjectCount:    s.ProjectCount,
		CompanyCount:    s.CompanyCount,
		TechCount:       s.TechCount,
	}
}
