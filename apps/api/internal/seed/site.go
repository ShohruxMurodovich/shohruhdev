package seed

import (
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// Timeline is the career narrative — jobs, education and the one genuine milestone.
//
// A separate table from experiences because the timeline interleaves employment with
// education into a single chronology, and because "became a team lead" is a career
// event that is not itself a job.
//
// IsMilestone is set on exactly two entries. A timeline where everything is a
// milestone emphasises nothing.
var Timeline = []domain.TimelineEntry{
	{
		Kind:       domain.TimelineEducation,
		Title:      "Full Stack Development programme",
		Subtitle:   "Najot Ta'lim",
		Icon:       "book-open",
		OccurredAt: month(2022, time.January),
		EndedAt:    ptr(month(2022, time.December)),
		SortOrder:  0,
	},
	{
		Kind:        domain.TimelineWork,
		Title:       "Frontend Developer",
		Subtitle:    "Progress Solution Technologies",
		Description: "First commercial role. Vue 3 rebuild of eduni.uz user flows for 5,000+ active students.",
		Icon:        "briefcase",
		OccurredAt:  month(2023, time.June),
		EndedAt:     ptr(month(2024, time.May)),
		IsMilestone: true,
		SortOrder:   1,
	},
	{
		Kind:        domain.TimelineEducation,
		Title:       "Accounting & Audit, part-time",
		Subtitle:    "Tashkent State University of Economics",
		Description: "Expected 2027, studied alongside full-time engineering work.",
		Icon:        "graduation-cap",
		OccurredAt:  month(2023, time.September),
		EndedAt:     nil,
		SortOrder:   2,
	},
	{
		Kind:        domain.TimelineWork,
		Title:       "Full Stack Developer",
		Subtitle:    "REALSOFT",
		Description: "Proctoring.uz rewritten to carry 10,000+ concurrent exam sessions; E-IMZO signatures for 15+ banks via Hujjat.uz.",
		Icon:        "briefcase",
		OccurredAt:  month(2024, time.February),
		EndedAt:     ptr(month(2026, time.March)),
		SortOrder:   3,
	},
	{
		Kind:     domain.TimelineAchievement,
		Title:    "Engineering Team Lead",
		Subtitle: "BM-Agency",
		Description: "Moved from building to leading: sole architect on a SaaS product delivered in 6 months, " +
			"directing a team of 3 while continuing full-time at REALSOFT.",
		Icon:        "trending-up",
		OccurredAt:  month(2025, time.October),
		EndedAt:     ptr(month(2026, time.March)),
		IsMilestone: true,
		SortOrder:   4,
	},
	{
		Kind:        domain.TimelineWork,
		Title:       "Full Stack Developer (React / Python / LLM)",
		Subtitle:    "Citi Fuel (Staff Atlantic LLC)",
		Description: "FinTech billing platform, Python ETL reconciliation, and an LLM copilot shipped into a production CRM.",
		Icon:        "briefcase",
		OccurredAt:  month(2026, time.March),
		EndedAt:     nil,
		SortOrder:   5,
	},
}

// SettingSeed is one setting with its admin metadata.
type SettingSeed struct {
	Key         string
	Value       string
	Kind        domain.SettingKind
	Group       string
	Label       string
	Description string
	IsPublic    bool
	SortOrder   int
}

// Settings is the editable site copy.
//
// The dividing line against environment config: a setting is content an editor may
// change at will, and a bad value here must be survivable. Secrets, connection
// strings and switches that could break the site live in the environment.
//
// IsPublic is true only for values the public site renders. It defaults to false in
// the schema so a newly added setting is private until someone deliberately exposes
// it — the safe direction for a mistake.
var Settings = []SettingSeed{
	// ---- site ----
	{
		Key: domain.SettingSiteTitle, Value: FullName + " — Full-Stack Engineer",
		Kind: domain.SettingString, Group: "site", Label: "Site title",
		Description: "Browser tab title and the default Open Graph title.",
		IsPublic:    true, SortOrder: 0,
	},
	{
		Key: domain.SettingSiteDescription, Value: Summary,
		Kind: domain.SettingText, Group: "site", Label: "Site description",
		Description: "Meta description and Open Graph description. Verbatim from the résumé summary.",
		IsPublic:    true, SortOrder: 1,
	},
	{
		Key: domain.SettingSiteKeywords,
		Value: "full-stack engineer, React, TypeScript, Python, Node.js, PostgreSQL, " +
			"LLM, RAG, FinTech, EdTech, Tashkent, Uzbekistan",
		Kind: domain.SettingString, Group: "site", Label: "Keywords",
		Description: "Comma-separated. Low SEO weight now, but still read by some aggregators.",
		IsPublic:    true, SortOrder: 2,
	},
	{
		Key: domain.SettingSiteAuthor, Value: FullName,
		Kind: domain.SettingString, Group: "site", Label: "Author",
		IsPublic: true, SortOrder: 3,
	},

	// ---- hero ----
	{
		Key: domain.SettingHeroHeadline, Value: "I build systems that hold up in production.",
		Kind: domain.SettingString, Group: "hero", Label: "Hero headline",
		Description: "The first line a visitor reads.",
		IsPublic:    true, SortOrder: 0,
	},
	{
		Key: domain.SettingHeroSubhead,
		Value: "Full-stack engineer, 3+ years across FinTech, EdTech and enterprise software — " +
			"from Frontend Developer to Engineering Team Lead. React and Vue front ends, " +
			"Python and Node.js services, PostgreSQL pipelines, and LLM tooling that shipped " +
			"to real users.",
		Kind: domain.SettingText, Group: "hero", Label: "Hero subheadline",
		IsPublic: true, SortOrder: 1,
	},
	{
		// Comma-separated, consumed by the typing animation. Every term is one the
		// résumé actually uses — a typing animation that cycles aspirational titles
		// is the fastest way to lose a senior reader.
		Key: domain.SettingHeroTypingWords,
		Value: "Full-Stack Engineer,Engineering Team Lead,FinTech & EdTech,LLM Tooling," +
			"React · Python · Node.js",
		Kind: domain.SettingString, Group: "hero", Label: "Typing animation words",
		Description: "Comma-separated. Cycled by the hero typing effect.",
		IsPublic:    true, SortOrder: 2,
	},
	{
		Key: domain.SettingHeroAvailability, Value: "Open to senior full-stack and team-lead roles",
		Kind: domain.SettingString, Group: "hero", Label: "Availability",
		Description: "Shown as a status pill in the hero. Clear this to hide the pill.",
		IsPublic:    true, SortOrder: 3,
	},

	// ---- about ----
	{
		Key: domain.SettingAboutBio, Value: Summary,
		Kind: domain.SettingText, Group: "about", Label: "Bio",
		Description: "Verbatim from the résumé summary.",
		IsPublic:    true, SortOrder: 0,
	},
	{
		Key: domain.SettingAboutPhilosophy,
		Value: "The interesting part of a system is rarely the happy path. Reconciling three " +
			"feeds that disagree, invigilating an exam without adding latency a student would " +
			"feel, constraining an LLM so a confident wrong answer cannot pass for a right one " +
			"— that is where the engineering is. I prefer the conventional solution that three " +
			"engineers can maintain over the clever one that only I can.",
		Kind: domain.SettingText, Group: "about", Label: "Engineering philosophy",
		IsPublic: true, SortOrder: 1,
	},

	// ---- contact ----
	{
		Key: domain.SettingContactEmail, Value: Email,
		Kind: domain.SettingString, Group: "contact", Label: "Public email",
		IsPublic: true, SortOrder: 0,
	},
	{
		Key: domain.SettingContactPhone, Value: Phone,
		Kind: domain.SettingString, Group: "contact", Label: "Phone",
		IsPublic: true, SortOrder: 1,
	},
	{
		Key: domain.SettingContactLocation, Value: Location,
		Kind: domain.SettingString, Group: "contact", Label: "Location",
		IsPublic: true, SortOrder: 2,
	},
	{
		Key: domain.SettingContactTimezone, Value: "Asia/Tashkent (UTC+5)",
		Kind: domain.SettingString, Group: "contact", Label: "Timezone",
		Description: "Shown next to the contact form so a recruiter in another zone knows when to expect a reply.",
		IsPublic:    true, SortOrder: 3,
	},

	// ---- features ----
	{
		Key: domain.SettingFeatureComments, Value: "true",
		Kind: domain.SettingBoolean, Group: "features", Label: "Blog comments",
		Description: "Read per request, not at boot, so a spam wave can be stopped from the " +
			"admin panel without a redeploy. Turning it off hides the form; existing " +
			"threads keep rendering, because closing comments must not erase conversations " +
			"that already happened.",
		IsPublic: true, SortOrder: 0,
	},
	{
		Key: domain.SettingFeatureTestimonials, Value: "true",
		Kind: domain.SettingBoolean, Group: "features", Label: "Testimonials section",
		Description: "On, but the section stays hidden while the table is empty. " +
			"The flag is the override for hiding it even once real quotes exist.",
		IsPublic: true, SortOrder: 1,
	},
	{
		Key: domain.SettingFeatureAnalytics, Value: "true",
		Kind: domain.SettingBoolean, Group: "features", Label: "Analytics",
		Description: "Cookieless, salted daily-rotating visitor hash. No PII.",
		IsPublic:    true, SortOrder: 2,
	},
}
