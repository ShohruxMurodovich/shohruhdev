package handler

import (
	"errors"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/githubstats"
)

// GitHub serves the GitHub activity endpoint.
type GitHub struct {
	svc *githubstats.Service
}

// NewGitHub constructs the handler.
func NewGitHub(svc *githubstats.Service) *GitHub { return &GitHub{svc: svc} }

// Activity returns the contribution heatmap, repositories and language breakdown.
//
// A GitHub failure answers 200 with a null payload and meta.degraded, not 5xx. The
// reasoning: the heatmap is one widget on an otherwise healthy page, and a missing
// GITHUB_TOKEN is a configuration gap rather than a server fault. A 503 here would
// make a Server Component render an error boundary over content that is entirely
// fine, and would put a red line in the monitoring for a token nobody has issued yet.
func (h *GitHub) Activity(c fiber.Ctx) error {
	activity, err := h.svc.Activity(c.Context())
	if err != nil {
		if errors.Is(err, domain.ErrDegraded) {
			// The reason is the error's own message, which names the actual cause
			// — missing token, GitHub 401, network failure. The client displays a
			// skeleton either way, but the reason is what makes the browser's
			// network tab enough to diagnose it.
			return response.Degraded(c, err.Error())
		}
		return response.Fail(c, err)
	}
	return response.OK(c, dto.GitHubActivityFrom(activity))
}
