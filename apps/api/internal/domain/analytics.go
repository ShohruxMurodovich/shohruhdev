package domain

import (
	"time"

	"github.com/google/uuid"
)

// EventKind is the type of a tracked interaction.
type EventKind string

const (
	EventPageView EventKind = "pageview"
	EventClick    EventKind = "click"
	EventDownload EventKind = "download"
	EventToolUse  EventKind = "tool_use"
	EventTerminal EventKind = "terminal_command"
	EventSearch   EventKind = "search"
	EventContact  EventKind = "contact_submit"
	EventOutbound EventKind = "outbound_link"
)

func (k EventKind) Valid() bool {
	switch k {
	case EventPageView, EventClick, EventDownload, EventToolUse,
		EventTerminal, EventSearch, EventContact, EventOutbound:
		return true
	}
	return false
}

// AnalyticsEvent is one tracked interaction.
//
// Cookieless and PII-free by construction. There is no visitor ID, no IP column
// and no fingerprint — only VisitorHash, which is salted with a value that
// rotates daily. That rotation is the entire privacy design: within a day the hash
// distinguishes visitors well enough to count them, and across days it cannot
// correlate anyone, so there is nothing to leak and nothing to subpoena.
//
// The table is range-partitioned by month and old partitions are dropped, which is
// both the retention policy and the only sane way to delete from a table this
// shape — a DELETE across hundreds of millions of rows is a maintenance event.
type AnalyticsEvent struct {
	ID   uuid.UUID
	Kind EventKind

	// Path is the normalised route, with dynamic segments collapsed
	// (`/blog/:slug`). Storing the raw path would make every article its own
	// cardinality bucket for no analytical gain.
	Path string
	// RawPath is kept for top-content reporting, where the specific article
	// genuinely is the thing being measured.
	RawPath string

	// VisitorHash = sha256(daily_salt + date + ip + user_agent).
	// Not reversible, not stable across days.
	VisitorHash string
	// SessionHash groups events within a single visit.
	SessionHash string

	// Referrer is the referring host only, never the full URL — a full referrer
	// can carry query parameters containing personal data from the other site.
	ReferrerHost string
	// UTM fields, when present.
	UTMSource   string
	UTMMedium   string
	UTMCampaign string

	// Coarse client hints. Deliberately low-resolution: enough to know mobile
	// versus desktop, not enough to fingerprint.
	DeviceType string
	OS         string
	Browser    string
	Country    string

	// Metadata carries event-specific detail — which tool, which command,
	// which search term.
	Metadata map[string]any

	// DurationMs is time-on-page for pageviews, 0 when unknown.
	DurationMs int

	OccurredAt time.Time
	CreatedAt  time.Time
}

// AnalyticsRange bounds a stats query.
type AnalyticsRange struct {
	From time.Time
	To   time.Time
}

// LastDays returns a range covering the trailing n days, inclusive of today.
func LastDays(now time.Time, n int) AnalyticsRange {
	return AnalyticsRange{
		From: now.AddDate(0, 0, -n).Truncate(24 * time.Hour),
		To:   now,
	}
}

// TimeSeriesPoint is one bucket in a time series.
type TimeSeriesPoint struct {
	Bucket time.Time `json:"bucket"`
	Value  int64     `json:"value"`
}

// LabelledCount is a name/count pair for the "top N" panels.
type LabelledCount struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// AnalyticsSummary is the admin dashboard payload.
type AnalyticsSummary struct {
	Range AnalyticsRange `json:"range"`

	TotalViews     int64 `json:"total_views"`
	UniqueVisitors int64 `json:"unique_visitors"`
	TotalSessions  int64 `json:"total_sessions"`

	// AvgDurationMs and BounceRate are approximations: without cross-day
	// identity, "bounce" means a single-event session, which is a reasonable
	// proxy but not the classical definition. Named accordingly so nobody
	// mistakes it for a comparable industry metric.
	AvgDurationMs int64   `json:"avg_duration_ms"`
	BounceRate    float64 `json:"bounce_rate"`

	ViewsSeries    []TimeSeriesPoint `json:"views_series"`
	VisitorsSeries []TimeSeriesPoint `json:"visitors_series"`

	TopPages     []LabelledCount `json:"top_pages"`
	TopReferrers []LabelledCount `json:"top_referrers"`
	TopCountries []LabelledCount `json:"top_countries"`
	TopTools     []LabelledCount `json:"top_tools"`
	Devices      []LabelledCount `json:"devices"`
	Browsers     []LabelledCount `json:"browsers"`
}

// DashboardStats is the headline counter row in the admin.
type DashboardStats struct {
	Projects        int64 `json:"projects"`
	PublishedPosts  int64 `json:"published_posts"`
	DraftPosts      int64 `json:"draft_posts"`
	PendingComments int64 `json:"pending_comments"`
	UnreadMessages  int64 `json:"unread_messages"`
	MediaCount      int64 `json:"media_count"`
	ViewsToday      int64 `json:"views_today"`
	ViewsThisMonth  int64 `json:"views_this_month"`
}

// PublicStats is the statistics strip on the landing page.
//
// YearsExperience and the project/commit counts are derived from real data —
// the experience table and the GitHub API — rather than hardcoded, so they stay
// true without anyone remembering to update a number.
type PublicStats struct {
	YearsExperience   float32 `json:"years_experience"`
	ProjectsCompleted int64   `json:"projects_completed"`
	TotalCommits      int64   `json:"total_commits"`
	Technologies      int64   `json:"technologies"`
	BlogPosts         int64   `json:"blog_posts"`
	// Degraded is true when an upstream (GitHub) could not be reached, so the
	// UI can show what it has instead of a wrong zero.
	Degraded bool `json:"degraded"`
}
