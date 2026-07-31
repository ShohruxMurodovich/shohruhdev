// Package dto holds the wire shapes.
//
// Separate types from the domain entities, not a convenience layer over them. Three
// reasons, in order of how much trouble each one causes when skipped:
//
//  1. Serialising domain entities directly makes every internal field public API.
//     Adding a field to an entity would silently change the response, and removing
//     one would break clients who found it.
//  2. The wire shape differs from the storage shape. A cover image is a media ID in
//     the database and a URL plus dimensions plus a blur placeholder on the wire.
//  3. Field names are a contract. snake_case here, Go names in the domain, and the
//     translation lives in one place per resource.
package dto

import (
	"strings"
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// Media is an image or document as the browser needs it.
type Media struct {
	ID  string `json:"id"`
	URL string `json:"url"`
	Alt string `json:"alt"`

	// Width and Height are 0 for non-images. next/image needs both to reserve
	// layout space; omitting them is what causes the image to shift the page as it
	// loads, which is most of a bad CLS score.
	Width  int `json:"width"`
	Height int `json:"height"`

	// BlurDataURL is a tiny inline LQIP for placeholder="blur".
	BlurDataURL string `json:"blur_data_url,omitempty"`
	Caption     string `json:"caption,omitempty"`
	MimeType    string `json:"mime_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

// MediaFrom maps a domain entity, resolving the object key to a public URL.
//
// Returns nil for a nil input so a missing cover image serialises as `null` rather
// than an object full of empty strings that the client then has to check field by
// field.
func MediaFrom(m *domain.Media, baseURL string) *Media {
	if m == nil {
		return nil
	}
	return &Media{
		ID:          m.ID.String(),
		URL:         MediaURL(m.Bucket, m.Key, baseURL),
		Alt:         m.Alt,
		Width:       m.Width,
		Height:      m.Height,
		BlurDataURL: m.BlurDataURL,
		Caption:     m.Caption,
		MimeType:    m.MimeType,
		SizeBytes:   m.SizeBytes,
	}
}

// MediaURL joins the public storage origin, bucket and object key.
//
// Built here rather than stored on the row: the origin differs between environments
// (localhost:9000 in development, media.shohruhdev.uz in production), and a stored
// absolute URL would break every image the moment the domain changed.
func MediaURL(bucket, key, baseURL string) string {
	if key == "" {
		return ""
	}
	base := strings.TrimSuffix(baseURL, "/")
	return base + "/" + bucket + "/" + strings.TrimPrefix(key, "/")
}

// Category is a taxonomy entry.
type Category struct {
	ID    string `json:"id"`
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Icon  string `json:"icon,omitempty"`
	Count int    `json:"count"`
}

// CategoryFrom maps a domain entity.
func CategoryFrom(c domain.Category) Category {
	return Category{
		ID:    c.ID.String(),
		Slug:  c.Slug,
		Name:  c.Name,
		Icon:  c.Icon,
		Count: c.ItemCount,
	}
}

// CategoryPtrFrom maps an optional category.
func CategoryPtrFrom(c *domain.Category) *Category {
	if c == nil {
		return nil
	}
	out := CategoryFrom(*c)
	return &out
}

// Date is a date-only value on the wire, formatted YYYY-MM-DD.
//
// Not an RFC3339 timestamp. An employment start date has no meaningful time or
// zone, and serialising it as `2024-02-01T00:00:00Z` invites a client in a negative
// UTC offset to render it as January 31st — a bug that only appears for some
// visitors, which is the worst kind.
type Date string

// DateFrom formats a time as a date.
func DateFrom(t time.Time) Date {
	return Date(t.UTC().Format("2006-01-02"))
}

// DatePtrFrom formats an optional time. A nil input means "ongoing" and serialises
// as null, which the UI renders as "Present".
func DatePtrFrom(t *time.Time) *Date {
	if t == nil {
		return nil
	}
	d := DateFrom(*t)
	return &d
}

// nonNilStrings guarantees `[]` rather than `null` on the wire, so a client can call
// .map() without a null check on every array field.
func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
