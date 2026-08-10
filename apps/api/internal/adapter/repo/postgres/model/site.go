package model

import (
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// ---------------------------------------------------------------------------
// messages
// ---------------------------------------------------------------------------

// Message is the messages row.
type Message struct {
	ID      uuid.UUID `gorm:"column:id;primaryKey"`
	Name    string    `gorm:"column:name"`
	Email   string    `gorm:"column:email"`
	Subject string    `gorm:"column:subject"`
	Body    string    `gorm:"column:body"`

	Company string `gorm:"column:company"`
	Budget  string `gorm:"column:budget"`

	Status string `gorm:"column:status"`

	SpamScore  int    `gorm:"column:spam_score"`
	SpamReason string `gorm:"column:spam_reason"`

	IPHash    string `gorm:"column:ip_hash"`
	UserAgent string `gorm:"column:user_agent"`
	Referrer  string `gorm:"column:referrer"`

	EmailSent  bool   `gorm:"column:email_sent"`
	EmailError string `gorm:"column:email_error"`

	Notes string `gorm:"column:notes"`

	Timestamps
	SoftDelete
}

func (Message) TableName() string { return "messages" }

// ToDomain converts the row to a domain entity.
func (m Message) ToDomain() domain.Message {
	return domain.Message{
		ID:         m.ID,
		Name:       m.Name,
		Email:      m.Email,
		Subject:    m.Subject,
		Body:       m.Body,
		Company:    m.Company,
		Budget:     m.Budget,
		Status:     domain.MessageStatus(m.Status),
		SpamScore:  m.SpamScore,
		SpamReason: m.SpamReason,
		IPHash:     m.IPHash,
		UserAgent:  m.UserAgent,
		Referrer:   m.Referrer,
		EmailSent:  m.EmailSent,
		EmailError: m.EmailError,
		Notes:      m.Notes,
		Timestamps: domain.Timestamps{
			CreatedAt: m.CreatedAt,
			UpdatedAt: m.UpdatedAt,
		},
		SoftDelete: domain.SoftDelete{DeletedAt: timePtr(m.DeletedAt)},
	}
}

// MessageFromDomain converts a domain entity to a row.
func MessageFromDomain(m domain.Message) Message {
	return Message{
		ID:         m.ID,
		Name:       m.Name,
		Email:      m.Email,
		Subject:    m.Subject,
		Body:       m.Body,
		Company:    m.Company,
		Budget:     m.Budget,
		Status:     string(m.Status),
		SpamScore:  m.SpamScore,
		SpamReason: m.SpamReason,
		IPHash:     m.IPHash,
		UserAgent:  m.UserAgent,
		Referrer:   m.Referrer,
		EmailSent:  m.EmailSent,
		EmailError: m.EmailError,
		Notes:      m.Notes,
		SoftDelete: SoftDelete{DeletedAt: deletedAt(m.DeletedAt)},
	}
}

// ---------------------------------------------------------------------------
// settings
// ---------------------------------------------------------------------------

// Setting is the settings row.
type Setting struct {
	ID    uuid.UUID `gorm:"column:id;primaryKey"`
	Key   string    `gorm:"column:key"`
	Value string    `gorm:"column:value"`
	Kind  string    `gorm:"column:kind"`

	// "group" is a reserved word in SQL, which is why the column is quoted in
	// the migration. The tag has to name it exactly as declared or GORM emits an
	// unquoted identifier and Postgres rejects the statement.
	Group       string `gorm:"column:group"`
	Label       string `gorm:"column:label"`
	Description string `gorm:"column:description"`
	SortOrder   int    `gorm:"column:sort_order"`

	IsPublic bool `gorm:"column:is_public"`

	Timestamps
}

func (Setting) TableName() string { return "settings" }

// ToDomain converts the row to a domain entity.
func (s Setting) ToDomain() domain.Setting {
	return domain.Setting{
		ID:          s.ID,
		Key:         s.Key,
		Value:       s.Value,
		Kind:        domain.SettingKind(s.Kind),
		Group:       s.Group,
		Label:       s.Label,
		Description: s.Description,
		SortOrder:   s.SortOrder,
		IsPublic:    s.IsPublic,
		Timestamps: domain.Timestamps{
			CreatedAt: s.CreatedAt,
			UpdatedAt: s.UpdatedAt,
		},
	}
}

// SettingFromDomain converts a domain entity to a row.
func SettingFromDomain(s domain.Setting) Setting {
	return Setting{
		ID:          s.ID,
		Key:         s.Key,
		Value:       s.Value,
		Kind:        string(s.Kind),
		Group:       s.Group,
		Label:       s.Label,
		Description: s.Description,
		SortOrder:   s.SortOrder,
		IsPublic:    s.IsPublic,
	}
}

// ---------------------------------------------------------------------------
// analytics
// ---------------------------------------------------------------------------

// AnalyticsEvent is one row of the partitioned events table.
//
// No SoftDelete and no UpdatedAt: the table is append-only and partition-dropped.
// A row is never edited, and "deleting" a month is detaching a partition.
type AnalyticsEvent struct {
	ID   uuid.UUID `gorm:"column:id;primaryKey"`
	Kind string    `gorm:"column:kind"`

	Path    string `gorm:"column:path"`
	RawPath string `gorm:"column:raw_path"`

	VisitorHash string `gorm:"column:visitor_hash"`
	SessionHash string `gorm:"column:session_hash"`

	ReferrerHost string `gorm:"column:referrer_host"`
	UTMSource    string `gorm:"column:utm_source"`
	UTMMedium    string `gorm:"column:utm_medium"`
	UTMCampaign  string `gorm:"column:utm_campaign"`

	DeviceType string `gorm:"column:device_type"`
	OS         string `gorm:"column:os"`
	Browser    string `gorm:"column:browser"`
	Country    string `gorm:"column:country"`

	Metadata   JSONColumn[map[string]any] `gorm:"column:metadata;type:jsonb"`
	DurationMs int                        `gorm:"column:duration_ms"`

	// OccurredAt is part of the PRIMARY KEY, because a partitioned table's key
	// must include the partition column.
	OccurredAt time.Time `gorm:"column:occurred_at;primaryKey"`
	CreatedAt  time.Time `gorm:"column:created_at"`
}

// TableName pins the parent table. Inserts go to the parent and Postgres routes
// them to the right partition.
func (AnalyticsEvent) TableName() string { return "analytics_events" }

// AnalyticsEventFromDomain converts a domain event to a row.
func AnalyticsEventFromDomain(e domain.AnalyticsEvent) AnalyticsEvent {
	row := AnalyticsEvent{
		ID:           e.ID,
		Kind:         string(e.Kind),
		Path:         e.Path,
		RawPath:      e.RawPath,
		VisitorHash:  e.VisitorHash,
		SessionHash:  e.SessionHash,
		ReferrerHost: e.ReferrerHost,
		UTMSource:    e.UTMSource,
		UTMMedium:    e.UTMMedium,
		UTMCampaign:  e.UTMCampaign,
		DeviceType:   e.DeviceType,
		OS:           e.OS,
		Browser:      e.Browser,
		Country:      e.Country,
		Metadata:     JSONColumn[map[string]any]{Data: e.Metadata},
		DurationMs:   e.DurationMs,
		OccurredAt:   e.OccurredAt,
	}
	if row.ID == uuid.Nil {
		row.ID = domain.NewID()
	}
	// The metadata column is CHECKed to be a JSON OBJECT, and a nil map marshals
	// to `null` — which fails that constraint and takes the whole batch with it.
	if row.Metadata.Data == nil {
		row.Metadata.Data = map[string]any{}
	}
	return row
}

// ToDomain converts a row to a domain event.
func (e AnalyticsEvent) ToDomain() domain.AnalyticsEvent {
	return domain.AnalyticsEvent{
		ID:           e.ID,
		Kind:         domain.EventKind(e.Kind),
		Path:         e.Path,
		RawPath:      e.RawPath,
		VisitorHash:  e.VisitorHash,
		SessionHash:  e.SessionHash,
		ReferrerHost: e.ReferrerHost,
		UTMSource:    e.UTMSource,
		UTMMedium:    e.UTMMedium,
		UTMCampaign:  e.UTMCampaign,
		DeviceType:   e.DeviceType,
		OS:           e.OS,
		Browser:      e.Browser,
		Country:      e.Country,
		Metadata:     e.Metadata.Data,
		DurationMs:   e.DurationMs,
		OccurredAt:   e.OccurredAt,
		CreatedAt:    e.CreatedAt,
	}
}
