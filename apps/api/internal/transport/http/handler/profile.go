package handler

import (
	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/profile"
)

// Profile serves the profile endpoints.
type Profile struct {
	svc          *profile.Service
	clock        domain.Clock
	mediaBaseURL string
}

// NewProfile constructs the handler.
func NewProfile(svc *profile.Service, clock domain.Clock, mediaBaseURL string) *Profile {
	return &Profile{svc: svc, clock: clock, mediaBaseURL: mediaBaseURL}
}

// Full returns the complete public profile.
func (h *Profile) Full(c fiber.Ctx) error {
	p, err := h.svc.Full(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	// One clock read for the whole payload, so every duration in the response is
	// measured against the same instant.
	return response.OK(c, dto.ProfileFrom(p, h.mediaBaseURL, h.clock.Now()))
}

// Stats returns the landing page's counter row.
func (h *Profile) Stats(c fiber.Ctx) error {
	stats, err := h.svc.Stats(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.StatsFrom(stats))
}

// Settings returns the public settings map.
func (h *Profile) Settings(c fiber.Ctx) error {
	settings, err := h.svc.Settings(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	if settings == nil {
		// An empty map, not null: a client doing settings["site.title"] on null
		// throws, and an unseeded database is a legitimate state.
		settings = domain.SettingsMap{}
	}
	return response.OK(c, settings)
}
