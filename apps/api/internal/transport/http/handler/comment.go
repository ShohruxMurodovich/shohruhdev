package handler

import (
	"strings"

	"log/slog"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/middleware"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/comment"
)

// Comment serves the blog comment endpoints.
type Comment struct {
	svc *comment.Service
	log *slog.Logger
}

// NewComment constructs the handler.
func NewComment(svc *comment.Service, log *slog.Logger) *Comment {
	return &Comment{svc: svc, log: log}
}

// Thread returns a post's approved comments.
func (h *Comment) Thread(c fiber.Ctx) error {
	roots, err := h.svc.Thread(c.Context(), c.Params("slug"))
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.CommentThreadFrom(roots, h.svc.Enabled(c.Context())))
}

// Submit accepts a new comment, which always enters moderation.
func (h *Comment) Submit(c fiber.Ctx) error {
	var req dto.CommentRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}

	// The honeypot is checked before validation and before any write.
	//
	// The response is a normal acceptance. Answering 400 would tell the bot's
	// author which field is the trap, and they would simply stop filling it —
	// silent acceptance means the bot believes it succeeded and the operator sees
	// nothing in the queue.
	if req.Honeypot != "" {
		h.log.Info("comment honeypot triggered; submission discarded",
			slog.String("post_slug", c.Params("slug")),
			slog.String("ip", middleware.ClientIP(c)),
			slog.String("user_agent", c.Get(fiber.HeaderUserAgent)))
		return response.Created(c, dto.CommentAccepted{
			Status:  string(domain.CommentPending),
			Message: pendingMessage,
		})
	}

	created, err := h.svc.Submit(c.Context(), comment.Submission{
		PostSlug: c.Params("slug"),
		ParentID: req.ParentID,
		Name:     req.Name,
		Email:    req.Email,
		Website:  req.Website,
		Body:     req.Body,

		// From the connection and headers, never from the body.
		//
		// middleware.ClientIP rather than c.IP(): the latter returns "" whenever
		// ProxyHeader is set and that header is absent, which would make the
		// per-author quota a no-op.
		RemoteIP:  middleware.ClientIP(c),
		UserAgent: c.Get(fiber.HeaderUserAgent),
	})
	if err != nil {
		return response.Fail(c, err)
	}

	// The same message whether the comment was queued or quarantined. Telling a
	// spammer their submission scored 85 tells them exactly what to change.
	return response.Created(c, dto.CommentAccepted{
		ID:      created.ID.String(),
		Status:  string(domain.CommentPending),
		Message: pendingMessage,
	})
}

// pendingMessage is what a commenter sees after submitting.
//
// It says the comment is awaiting review rather than implying it is live, because a
// visitor who does not see their comment appear and was told it was posted will
// submit it again — three times, usually.
const pendingMessage = "Thanks — your comment is awaiting review and will appear once it's approved."

// AdminList returns a page of comments for moderation.
func (h *Comment) AdminList(c fiber.Ctx) error {
	page, err := h.svc.AdminList(c.Context(),
		domain.CommentStatus(strings.TrimSpace(c.Query("status"))),
		queryInt(c, "page", 0), queryInt(c, "per_page", 0))
	if err != nil {
		return response.Fail(c, err)
	}

	items := make([]dto.AdminComment, 0, len(page.Items))
	for _, comment := range page.Items {
		items = append(items, dto.AdminCommentFrom(comment))
	}
	return response.Paginated(c, domain.Page[dto.AdminComment]{
		Items: items, Page: page.Page, PerPage: page.PerPage,
		Total: page.Total, TotalPages: page.TotalPages,
	})
}

// Moderate changes a comment's status.
func (h *Comment) Moderate(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	var req dto.AdminStatusRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}

	status := domain.CommentStatus(strings.TrimSpace(req.Status))
	if err := h.svc.Moderate(c.Context(), id, status); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Comment marked "+string(status)+".")
}

// Delete removes a comment.
func (h *Comment) Delete(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.Delete(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Comment deleted.")
}
