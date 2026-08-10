// Package seed loads the site's real content into the database.
//
// SOURCE OF TRUTH: /Users/macboo/Documents/Shohrux_Abdullaev_Resume_EN.docx
//
// Every string in this file traces to that document. The achievement bullets are
// verbatim; the case-study prose is assembled from the facts those bullets state and
// adds no claim they do not support. Nothing here is invented, estimated, or rounded
// in a flattering direction.
//
// Two tables seed EMPTY and that is deliberate, not an oversight:
//
//   - certificates — the résumé lists none, and inventing a credential is fraud.
//   - testimonials — a fabricated quote attributes words to a real, named person who
//     never said them.
//
// The UI hides both sections while they are empty rather than rendering an
// empty-state message, so the page reads as complete rather than unfinished.
package seed

import (
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// Identity, from the résumé header.
const (
	FullName = "Shohrux Abdullaev"
	Location = "Tashkent, Uzbekistan"
	Phone    = "+998 93 105 5049"
	Email    = "shohrux.job@gmail.com"
	GitHub   = "ShohruxMurodovich"
	LinkedIn = "shohruh-abdullaev"
	Telegram = "shoxrux_ab"

	// Summary is the résumé's SUMMARY section, verbatim.
	Summary = "Full-stack engineer with 3+ years of commercial experience in FinTech, " +
		"EdTech and enterprise software, progressing from Frontend Developer to " +
		"Engineering Team Lead. Ships systems end to end: React/Vue front ends, Python " +
		"and Node.js services, PostgreSQL pipelines and LLM-powered internal tooling."
)

// month is a helper for the date-only values a résumé actually carries.
//
// Employment dates have no meaningful day, time or zone — "Mar 2026" is the whole
// fact. Anchoring to the first of the month at midnight UTC keeps every date
// comparable without inventing precision the source does not have.
func month(year int, m time.Month) time.Time {
	return time.Date(year, m, 1, 0, 0, 0, 0, time.UTC)
}

func ptr[T any](v T) *T { return &v }

// ---------------------------------------------------------------------------
// Skills — the résumé's SKILLS section, four groups, order preserved
// ---------------------------------------------------------------------------

// SkillGroupSeed is a group and its members.
type SkillGroupSeed struct {
	Slug   string
	Name   string
	Icon   string
	Skills []SkillSeed
}

// SkillSeed is one technology.
//
// Level is deliberately absent from every entry. The résumé does not rate these, and
// a self-assigned "4/5 in PostgreSQL" is a number with no method behind it — the
// kind of detail a senior reviewer discounts on sight. The schema supports levels
// for when a real basis exists; the seed leaves them at zero, and the UI renders no
// meter.
type SkillSeed struct {
	Name     string
	Icon     string
	Featured bool
}

// SkillGroups mirrors the résumé's four groups.
var SkillGroups = []SkillGroupSeed{
	{
		Slug: "languages", Name: "Languages", Icon: "code",
		Skills: []SkillSeed{
			{Name: "TypeScript", Icon: "typescript", Featured: true},
			{Name: "JavaScript", Icon: "javascript", Featured: true},
			{Name: "Python", Icon: "python", Featured: true},
			{Name: "PHP", Icon: "php"},
			{Name: "SQL", Icon: "database", Featured: true},
		},
	},
	{
		Slug: "frontend-backend", Name: "Frontend / Backend", Icon: "layers",
		Skills: []SkillSeed{
			{Name: "React", Icon: "react", Featured: true},
			{Name: "Vue.js", Icon: "vuedotjs", Featured: true},
			{Name: "Nuxt.js", Icon: "nuxtdotjs"},
			{Name: "WebSocket", Icon: "websocket"},
			{Name: "Node.js", Icon: "nodedotjs", Featured: true},
			{Name: "NestJS", Icon: "nestjs", Featured: true},
			{Name: "Express.js", Icon: "express"},
			{Name: "Laravel", Icon: "laravel"},
			{Name: "REST", Icon: "api"},
			{Name: "GraphQL", Icon: "graphql"},
		},
	},
	{
		// The differentiator. A full-stack engineer who has shipped an LLM agent
		// into a production CRM is a materially different candidate from one who
		// has read about it, so this group is surfaced prominently rather than
		// buried at the bottom of a skills list.
		Slug: "data-ai", Name: "Data / AI", Icon: "brain-circuit",
		Skills: []SkillSeed{
			{Name: "PostgreSQL", Icon: "postgresql", Featured: true},
			{Name: "MySQL", Icon: "mysql"},
			{Name: "MongoDB", Icon: "mongodb"},
			{Name: "Redis", Icon: "redis", Featured: true},
			{Name: "ETL", Icon: "workflow", Featured: true},
			{Name: "LLM APIs", Icon: "sparkles", Featured: true},
			{Name: "RAG", Icon: "library", Featured: true},
			{Name: "Prompt engineering", Icon: "message-square-code"},
			{Name: "NL-to-SQL agents", Icon: "terminal", Featured: true},
		},
	},
	{
		Slug: "infrastructure", Name: "Infrastructure", Icon: "server",
		Skills: []SkillSeed{
			{Name: "Docker", Icon: "docker", Featured: true},
			{Name: "CI/CD", Icon: "githubactions", Featured: true},
			{Name: "AWS", Icon: "amazonaws"},
			{Name: "Linux", Icon: "linux"},
			{Name: "Git", Icon: "git", Featured: true},
		},
	},
}

// ---------------------------------------------------------------------------
// Experience — four roles, achievement bullets verbatim from the résumé
// ---------------------------------------------------------------------------

// Experiences is the employment history.
//
// SortOrder ascends from the current role. The two REALSOFT/BM-Agency entries
// overlap by design: the résumé states the lead role was "Part-time, concurrent with
// REALSOFT", and that overlap is why the years-of-experience figure is computed as
// the union of these intervals rather than their sum — summing would claim roughly
// five years where the résumé says three.
var Experiences = []domain.Experience{
	{
		Company:        "Citi Fuel (Staff Atlantic LLC)",
		Title:          "Full Stack Developer (React / Python / LLM)",
		Location:       "Tashkent",
		EmploymentType: "Full-time",
		StartedAt:      month(2026, time.March),
		EndedAt:        nil, // Present
		SortOrder:      0,
		Highlights: []string{
			"Cut manual data entry ~60% by building Python and Node.js backend services: REST APIs, billing business logic, and integrations with EFS/WEX fuel-card networks, bank statement feeds and payment providers.",
			"Reduced daily reconciliation discrepancies to near zero by designing Python ETL/ingest pipelines that load and automatically match transactions, ACH/card refunds and money codes.",
			"Cut customer-service ticket handling time by shipping an LLM-based AI copilot in the CRM that answers natural-language questions over corporate data, suggests transaction matches, and generates SQL analytics without hand-written queries.",
			"Accelerated operator workflows and retired legacy widgets by developing the internal CRM in React + TypeScript — billing, customer service, reconciliation and limit-management panels — with real-time WebSocket updates that eliminated page reloads.",
			"Reduced vendor dependency and support cost by helping migrate billing and customer service off Zoho CRM onto an in-house PostgreSQL platform.",
		},
		TechStack: []string{
			"React", "TypeScript", "Python", "Node.js", "PostgreSQL",
			"WebSocket", "LLM APIs", "RAG", "ETL", "REST",
		},
	},
	{
		Company:  "BM-Agency",
		Title:    "Engineering Team Lead",
		Location: "Tashkent",
		// Verbatim from the résumé. Not normalised to "Part-time": the fact that
		// this ran concurrently with REALSOFT is real information, and an enum of
		// employment types would have thrown it away.
		EmploymentType: "Part-time, concurrent with REALSOFT",
		StartedAt:      month(2025, time.October),
		EndedAt:        ptr(month(2026, time.March)),
		SortOrder:      1,
		Highlights: []string{
			"Delivered a full-stack SaaS product on schedule in 6 months by designing and building it from scratch as sole architect on Vue / NestJS / PostgreSQL / Docker.",
			"Cut the defect backlog ~40% over the build by introducing code-review standards and Agile delivery practices.",
			"Grew and directed a team of 3 engineers by running technical interviews, writing specifications and planning sprint allocation.",
		},
		TechStack: []string{"Vue.js", "NestJS", "PostgreSQL", "Docker", "TypeScript"},
	},
	{
		Company:        "REALSOFT",
		Title:          "Full Stack Developer",
		Location:       "Tashkent",
		EmploymentType: "Full-time",
		StartedAt:      month(2024, time.February),
		EndedAt:        ptr(month(2026, time.March)),
		SortOrder:      2,
		Highlights: []string{
			"Enabled 10,000+ concurrent exam sessions on Proctoring.uz by rewriting the core system logic from scratch and implementing Face-ID identity verification.",
			"Reduced exam violations ~70% by building real-time invigilation — camera/microphone monitoring, tab-switch detection, suspicious-activity logging — with AES encryption on live streams and stored recordings.",
			"Gave 50,000+ registered students one-click exam launch from the e-learning interface by integrating Proctoring.uz with Kasbiy-Talim.uz over API.",
			"Cut average server response time ~35% under high concurrency by tuning request timeouts, connection pooling and audit logging.",
			"Enabled legally binding digital signatures for 15+ banks and organizations by integrating E-IMZO into the Hujjat.uz document platform.",
			"Shipped an encrypted anonymous employee-evaluation module in Smart Office (~25% faster load via lazy loading), plus Apple/Google OAuth and a 5-service REST integration layer for Travel-Invest.",
		},
		TechStack: []string{
			"Vue.js", "Nuxt.js", "Node.js", "PostgreSQL", "WebSocket",
			"REST", "Docker", "Laravel",
		},
	},
	{
		Company:        "Progress Solution Technologies",
		Title:          "Frontend Developer",
		Location:       "Tashkent",
		EmploymentType: "Full-time",
		StartedAt:      month(2023, time.June),
		EndedAt:        ptr(month(2024, time.May)),
		SortOrder:      3,
		Highlights: []string{
			"Reduced front-end error volume ~30% in 6 months by rebuilding key user flows and REST API integrations on Vue 3 for eduni.uz (Profi University, 5,000+ active students).",
			"Raised baseline code quality across the team by introducing linting standards and component-reuse practices.",
		},
		TechStack: []string{"Vue.js", "JavaScript", "REST", "SCSS"},
	},
}

// ---------------------------------------------------------------------------
// Education & languages
// ---------------------------------------------------------------------------

// Education is the résumé's EDUCATION & ADDITIONAL section.
var Education = []domain.Education{
	{
		Institution: "Tashkent State University of Economics",
		Degree:      "Bachelor's degree",
		Field:       "Accounting & Audit",
		Location:    "Tashkent, Uzbekistan",
		Description: "Part-time programme, studied alongside full-time engineering work.",
		// EndedAt nil with IsExpected true renders "Expected 2027". Setting an end
		// date instead would state a degree that has not been awarded.
		StartedAt:  month(2023, time.September),
		EndedAt:    nil,
		IsExpected: true,
		SortOrder:  0,
	},
	{
		Institution: "Najot Ta'lim",
		Degree:      "Full Stack Development programme",
		Field:       "Software Engineering",
		Location:    "Tashkent, Uzbekistan",
		StartedAt:   month(2022, time.January),
		EndedAt:     ptr(month(2022, time.December)),
		IsExpected:  false,
		SortOrder:   1,
	},
}

// Languages is the résumé's spoken-languages line.
var Languages = []domain.Language{
	{Name: "Uzbek", Code: "uz", Proficiency: "Native", SortOrder: 0},
	{Name: "Russian", Code: "ru", Proficiency: "C1", SortOrder: 1},
	{Name: "English", Code: "en", Proficiency: "B2", SortOrder: 2},
}

// ---------------------------------------------------------------------------
// Contact channels
// ---------------------------------------------------------------------------

// SocialLinks are the résumé header's channels.
//
// IsPrimary marks the three that appear in the hero button row. Phone and Telegram
// are visible but not primary: a recruiter's first move is email or LinkedIn, and a
// hero with five buttons has no call to action at all.
var SocialLinks = []domain.SocialLink{
	{
		Platform: domain.SocialGitHub, Label: "GitHub", Icon: "github",
		URL: "https://github.com/" + GitHub, Handle: "@" + GitHub,
		IsPrimary: true, IsVisible: true, SortOrder: 0,
	},
	{
		Platform: domain.SocialLinkedIn, Label: "LinkedIn", Icon: "linkedin",
		URL: "https://www.linkedin.com/in/" + LinkedIn, Handle: "in/" + LinkedIn,
		IsPrimary: true, IsVisible: true, SortOrder: 1,
	},
	{
		Platform: domain.SocialEmail, Label: "Email", Icon: "mail",
		URL: "mailto:" + Email, Handle: Email,
		IsPrimary: true, IsVisible: true, SortOrder: 2,
	},
	{
		Platform: domain.SocialTelegram, Label: "Telegram", Icon: "send",
		URL: "https://t.me/" + Telegram, Handle: "@" + Telegram,
		IsPrimary: false, IsVisible: true, SortOrder: 3,
	},
	{
		Platform: domain.SocialPhone, Label: "Phone", Icon: "phone",
		// The tel: scheme requires the number without spaces, or a phone dialler
		// silently fails to parse it.
		URL: "tel:+998931055049", Handle: Phone,
		IsPrimary: false, IsVisible: true, SortOrder: 4,
	},
}

// ---------------------------------------------------------------------------
// Categories
// ---------------------------------------------------------------------------

// Categories are the four domains the résumé itself names — "FinTech, EdTech and
// enterprise software" — plus SaaS for the BM-Agency product.
var Categories = []domain.Category{
	{Slug: "fintech", Name: "FinTech", Kind: domain.CategoryProject, Icon: "banknote", SortOrder: 0,
		Description: "Billing, reconciliation, payments and digital signatures."},
	{Slug: "edtech", Name: "EdTech", Kind: domain.CategoryProject, Icon: "graduation-cap", SortOrder: 1,
		Description: "Examination, proctoring and e-learning platforms."},
	{Slug: "enterprise", Name: "Enterprise", Kind: domain.CategoryProject, Icon: "building-2", SortOrder: 2,
		Description: "Internal tooling, document workflow and back-office systems."},
	{Slug: "saas", Name: "SaaS", Kind: domain.CategoryProject, Icon: "cloud", SortOrder: 3,
		Description: "Multi-tenant products built from scratch."},

	// Blog categories. Scoped by kind, which is why "engineering" can coexist with
	// a project category of the same slug without colliding — uniqueness is on
	// (kind, slug).
	{Slug: "engineering", Name: "Engineering", Kind: domain.CategoryBlog, Icon: "hammer", SortOrder: 0,
		Description: "How things are actually built, and what broke on the way."},
	{Slug: "security", Name: "Security", Kind: domain.CategoryBlog, Icon: "shield", SortOrder: 1,
		Description: "Boundaries, trust and the failures that stay quiet."},
	{Slug: "databases", Name: "Databases", Kind: domain.CategoryBlog, Icon: "database", SortOrder: 2,
		Description: "Postgres behaviour that is documented, surprising, or both."},
	{Slug: "design", Name: "Design Systems", Kind: domain.CategoryBlog, Icon: "palette", SortOrder: 3,
		Description: "Colour, contrast and accessibility as engineering problems."},
}
