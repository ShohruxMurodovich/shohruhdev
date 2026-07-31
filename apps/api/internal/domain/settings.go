package domain

import "github.com/google/uuid"

// SettingKind tells the admin UI which input to render, and the API how to
// validate the value.
type SettingKind string

const (
	SettingString  SettingKind = "string"
	SettingText    SettingKind = "text"
	SettingNumber  SettingKind = "number"
	SettingBoolean SettingKind = "boolean"
	SettingJSON    SettingKind = "json"
	SettingImage   SettingKind = "image"
	SettingURL     SettingKind = "url"
	SettingColor   SettingKind = "color"
)

func (k SettingKind) Valid() bool {
	switch k {
	case SettingString, SettingText, SettingNumber, SettingBoolean,
		SettingJSON, SettingImage, SettingURL, SettingColor:
		return true
	}
	return false
}

// Known setting keys. Content that changes without a deploy lives here; anything
// that changes behaviour lives in environment config instead.
//
// The dividing line matters: a setting is data an editor may change at will, and
// a bad value must be survivable. Secrets, connection strings and feature
// switches that could break the site are never settings.
const (
	SettingSiteTitle       = "site.title"
	SettingSiteDescription = "site.description"
	SettingSiteKeywords    = "site.keywords"
	SettingSiteAuthor      = "site.author"
	SettingOGImage         = "site.og_image"

	SettingHeroHeadline     = "hero.headline"
	SettingHeroSubhead      = "hero.subheadline"
	SettingHeroTypingWords  = "hero.typing_words"
	SettingHeroAvailability = "hero.availability"

	SettingAboutBio        = "about.bio"
	SettingAboutPhilosophy = "about.philosophy"
	SettingAboutPhoto      = "about.photo"

	SettingContactEmail    = "contact.email"
	SettingContactPhone    = "contact.phone"
	SettingContactLocation = "contact.location"
	SettingContactTimezone = "contact.timezone"
	SettingContactMapLat   = "contact.map_lat"
	SettingContactMapLng   = "contact.map_lng"

	SettingResumeMediaID = "resume.media_id"

	SettingFeatureComments     = "feature.comments_enabled"
	SettingFeatureTestimonials = "feature.testimonials_enabled"
	SettingFeatureAnalytics    = "feature.analytics_enabled"
)

// Setting is one editable key/value pair.
type Setting struct {
	ID    uuid.UUID
	Key   string
	Value string
	Kind  SettingKind

	// Group buckets settings into admin tabs.
	Group       string
	Label       string
	Description string
	SortOrder   int

	// IsPublic marks settings safe to expose on the public settings endpoint.
	// Defaults false, so a newly added setting is private until someone
	// deliberately publishes it — the safe direction for a mistake.
	IsPublic bool

	Timestamps
}

// SettingsMap is a key→value view for cheap lookup after loading the set once.
type SettingsMap map[string]string

// Get returns a value or a fallback.
func (m SettingsMap) Get(key, fallback string) string {
	if v, ok := m[key]; ok && v != "" {
		return v
	}
	return fallback
}

// Bool interprets a value as a boolean, defaulting to fallback when absent or
// unparseable. A malformed setting must not panic a request — it degrades to the
// default, which is why this returns no error.
func (m SettingsMap) Bool(key string, fallback bool) bool {
	v, ok := m[key]
	if !ok {
		return fallback
	}
	switch v {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	}
	return fallback
}
