package model

import (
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
