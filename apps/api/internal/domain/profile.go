package domain

import (
	"time"

	"github.com/google/uuid"
)

// SkillGroup labels a cluster of skills. A lookup value rather than an enum
// because the grouping is editorial — the résumé's four groups today could become
// five tomorrow without a schema change.
type SkillGroup struct {
	ID        uuid.UUID
	Slug      string
	Name      string
	Icon      string
	SortOrder int
	Skills    []Skill
	Timestamps
}

// Skill is one technology or capability.
type Skill struct {
	ID      uuid.UUID
	GroupID uuid.UUID
	Group   *SkillGroup
	Name    string
	// Icon is a lucide or simple-icons slug.
	Icon string
	// Level is 1–5, used for the visual meter. Optional: 0 means "don't render
	// a level", which is the honest default for a skill you don't want to
	// self-rate.
	Level int
	// YearsExperience is optional; 0 means unspecified.
	YearsExperience float32
	Featured        bool
	SortOrder       int
	Timestamps
}

// ValidLevel reports whether Level is in range or explicitly unset.
func (s Skill) ValidLevel() bool { return s.Level >= 0 && s.Level <= 5 }

// Experience is one employment entry.
type Experience struct {
	ID       uuid.UUID
	Company  string
	Title    string
	Location string
	// EmploymentType is free text — "Full-time", "Part-time, concurrent".
	// Deliberately not an enum: the résumé's "Part-time, concurrent with
	// REALSOFT" carries real information that a fixed vocabulary would lose.
	EmploymentType string

	Summary string
	// Highlights are the achievement bullets, Markdown, in display order.
	Highlights []string
	TechStack  []string

	CompanyURL    string
	CompanyLogoID *uuid.UUID
	CompanyLogo   *Media

	StartedAt time.Time
	// EndedAt nil means current.
	EndedAt   *time.Time
	SortOrder int

	Timestamps
}

// IsCurrent reports whether this is a present role.
func (e Experience) IsCurrent() bool { return e.EndedAt == nil }

// DurationMonths returns the length of the role in whole months, measured to now
// for a current role.
func (e Experience) DurationMonths(now time.Time) int {
	end := now
	if e.EndedAt != nil {
		end = *e.EndedAt
	}
	months := (end.Year()-e.StartedAt.Year())*12 + int(end.Month()) - int(e.StartedAt.Month())
	if months < 0 {
		return 0
	}
	return months
}

// TimelineKind categorises a timeline entry so the UI can pick an icon and
// colour without string-matching the title.
type TimelineKind string

const (
	TimelineWork        TimelineKind = "work"
	TimelineEducation   TimelineKind = "education"
	TimelineAchievement TimelineKind = "achievement"
	TimelineProject     TimelineKind = "project"
	TimelineCertificate TimelineKind = "certificate"
)

func (k TimelineKind) Valid() bool {
	switch k {
	case TimelineWork, TimelineEducation, TimelineAchievement, TimelineProject, TimelineCertificate:
		return true
	}
	return false
}

// TimelineEntry is one point on the career timeline. Separate from Experience
// because the timeline mixes jobs, education and milestones into a single
// chronological narrative.
type TimelineEntry struct {
	ID          uuid.UUID
	Kind        TimelineKind
	Title       string
	Subtitle    string
	Description string
	Icon        string
	// URL optionally links out to the referenced thing.
	URL string

	OccurredAt time.Time
	EndedAt    *time.Time
	// IsMilestone renders the entry with extra emphasis.
	IsMilestone bool
	SortOrder   int

	Timestamps
}

// Education is a formal qualification.
type Education struct {
	ID          uuid.UUID
	Institution string
	Degree      string
	Field       string
	Location    string
	Description string
	// Grade is optional.
	Grade string

	StartedAt time.Time
	// EndedAt nil with IsExpected true means "expected <year>", which is how an
	// in-progress degree is stated honestly.
	EndedAt    *time.Time
	IsExpected bool

	LogoID *uuid.UUID
	Logo   *Media

	SortOrder int
	Timestamps
}

// Certificate is a credential.
//
// This table seeds empty by design. There are no certificates in the résumé, and
// inventing credentials is not an option — the system exists so real ones can be
// added later, and the UI hides the section while it is empty.
type Certificate struct {
	ID           uuid.UUID
	Name         string
	Issuer       string
	Description  string
	CredentialID string
	// CredentialURL is the verification link. A certificate nobody can verify
	// is decoration, so the UI surfaces this prominently when present.
	CredentialURL string

	IssuedAt time.Time
	// ExpiresAt nil means it does not expire.
	ExpiresAt *time.Time

	ImageID *uuid.UUID
	Image   *Media

	SortOrder int
	Timestamps
}

// IsExpired reports whether the credential has lapsed.
func (c Certificate) IsExpired(now time.Time) bool {
	return c.ExpiresAt != nil && c.ExpiresAt.Before(now)
}

// Testimonial is a quote from a colleague or client.
//
// Also seeds empty, and for a stronger reason than certificates: a fabricated
// testimonial attributes words to a real, named person who never said them.
// The section stays hidden until a genuine quote exists.
type Testimonial struct {
	ID            uuid.UUID
	AuthorName    string
	AuthorTitle   string
	AuthorCompany string
	AuthorURL     string
	AvatarID      *uuid.UUID
	Avatar        *Media

	Quote string
	// Rating is 1–5, optional (0 = don't render stars).
	Rating int

	// RelatedProjectID ties the quote to specific work, which makes it far
	// more credible than a free-floating compliment.
	RelatedProjectID *uuid.UUID
	RelatedProject   *Project

	// IsPublished gates display. Defaults false: a quote is not shown until
	// someone deliberately publishes it.
	IsPublished bool
	Featured    bool
	SortOrder   int

	// ReceivedAt is when the quote was given, not when the row was written.
	ReceivedAt *time.Time

	Timestamps
}

// SocialPlatform identifies a social link.
type SocialPlatform string

const (
	SocialGitHub   SocialPlatform = "github"
	SocialLinkedIn SocialPlatform = "linkedin"
	SocialTelegram SocialPlatform = "telegram"
	SocialEmail    SocialPlatform = "email"
	SocialTwitter  SocialPlatform = "twitter"
	SocialWebsite  SocialPlatform = "website"
	SocialPhone    SocialPlatform = "phone"
)

// SocialLink is one contact channel.
type SocialLink struct {
	ID       uuid.UUID
	Platform SocialPlatform
	Label    string
	URL      string
	Handle   string
	Icon     string
	// IsPrimary marks the links that appear in the hero button row, as opposed
	// to the fuller list in the footer.
	IsPrimary bool
	IsVisible bool
	SortOrder int
	Timestamps
}

// Language is a spoken language and proficiency.
type Language struct {
	ID   uuid.UUID
	Name string
	Code string
	// Proficiency is free text: "Native", "C1", "B2". Not an enum — CEFR
	// levels and words like "Native" coexist on real résumés.
	Proficiency string
	SortOrder   int
	Timestamps
}

// Valid reports whether the platform is one the site knows how to render.
//
// An unknown platform would reach the UI with no icon and no link handling, so it
// is rejected at the boundary rather than rendered as a bare string.
func (p SocialPlatform) Valid() bool {
	switch p {
	case SocialGitHub, SocialLinkedIn, SocialTelegram, SocialEmail,
		SocialTwitter, SocialWebsite, SocialPhone:
		return true
	default:
		return false
	}
}

// SocialPlatformList is the human-readable allowlist, for error messages.
func SocialPlatformList() string {
	return "github, linkedin, telegram, email, twitter, website, phone"
}
