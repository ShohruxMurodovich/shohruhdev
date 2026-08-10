package handler

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/middleware"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/analytics"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/contact"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/settings"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/user"
)

// AdminSystem serves the inbox, settings, accounts and dashboard endpoints.
type AdminSystem struct {
	messages  *contact.Service
	settings  *settings.Service
	users     *user.Service
	analytics *analytics.Service
}

// NewAdminSystem constructs the handler.
func NewAdminSystem(messages *contact.Service, set *settings.Service, users *user.Service, stats *analytics.Service) *AdminSystem {
	return &AdminSystem{messages: messages, settings: set, users: users, analytics: stats}
}

// ---------------------------------------------------------------------------
// dashboard and analytics
// ---------------------------------------------------------------------------

// Dashboard returns the headline counter row.
func (h *AdminSystem) Dashboard(c fiber.Ctx) error {
	stats, err := h.analytics.Dashboard(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, stats)
}

// Analytics returns the traffic summary for a range.
func (h *AdminSystem) Analytics(c fiber.Ctx) error {
	summary, err := h.analytics.Summary(c.Context(), queryInt(c, "days", 30))
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, summary)
}

// ---------------------------------------------------------------------------
// inbox
// ---------------------------------------------------------------------------

// ListMessages returns a page of the inbox.
func (h *AdminSystem) ListMessages(c fiber.Ctx) error {
	page, err := h.messages.Inbox(c.Context(), contact.InboxQuery{
		Page:           queryInt(c, "page", 0),
		PerPage:        queryInt(c, "per_page", 0),
		Sort:           c.Query("sort"),
		Status:         domain.MessageStatus(strings.TrimSpace(c.Query("status"))),
		Search:         strings.TrimSpace(c.Query("q")),
		IncludeSpam:    queryFlag(c, "include_spam"),
		IncludeDeleted: queryFlag(c, "include_deleted"),
	})
	if err != nil {
		return response.Fail(c, err)
	}

	items := make([]dto.AdminMessage, 0, len(page.Items))
	for _, m := range page.Items {
		items = append(items, dto.AdminMessageFrom(m))
	}
	return response.Paginated(c, domain.Page[dto.AdminMessage]{
		Items: items, Page: page.Page, PerPage: page.PerPage,
		Total: page.Total, TotalPages: page.TotalPages,
	})
}

// GetMessage returns one submission and marks it read.
func (h *AdminSystem) GetMessage(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}

	// Marked read BEFORE loading, so the response carries the new status rather
	// than a stale one the client would have to correct locally.
	if err := h.messages.MarkRead(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	message, err := h.messages.Message(c.Context(), id)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminMessageFrom(*message))
}

// TriageMessage updates a message's handling state.
func (h *AdminSystem) TriageMessage(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	var req dto.AdminTriageRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}

	message, err := h.messages.Triage(c.Context(), id, contact.TriageInput{
		Status: domain.MessageStatus(strings.TrimSpace(req.Status)),
		Notes:  req.Notes,
	})
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminMessageFrom(*message))
}

// DeleteMessage moves a submission to the bin.
func (h *AdminSystem) DeleteMessage(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.messages.Delete(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Message deleted.")
}

// ---------------------------------------------------------------------------
// settings
// ---------------------------------------------------------------------------

// ListSettings returns every setting.
func (h *AdminSystem) ListSettings(c fiber.Ctx) error {
	all, err := h.settings.All(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	out := make([]dto.AdminSetting, 0, len(all))
	for _, setting := range all {
		out = append(out, dto.AdminSettingFrom(setting))
	}
	return response.OK(c, out)
}

// UpdateSettings applies a batch of changes.
func (h *AdminSystem) UpdateSettings(c fiber.Ctx) error {
	var req dto.AdminSettingsRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}

	updates := make([]settings.Update, 0, len(req.Settings))
	for _, entry := range req.Settings {
		updates = append(updates, settings.Update{Key: entry.Key, Value: entry.Value})
	}

	all, err := h.settings.UpdateMany(c.Context(), updates)
	if err != nil {
		return response.Fail(c, err)
	}
	out := make([]dto.AdminSetting, 0, len(all))
	for _, setting := range all {
		out = append(out, dto.AdminSettingFrom(setting))
	}
	return response.OK(c, out)
}

// ---------------------------------------------------------------------------
// accounts
// ---------------------------------------------------------------------------

// ListUsers returns a page of accounts.
func (h *AdminSystem) ListUsers(c fiber.Ctx) error {
	page, err := h.users.List(c.Context(), queryInt(c, "page", 0), queryInt(c, "per_page", 0))
	if err != nil {
		return response.Fail(c, err)
	}
	items := make([]dto.AdminUser, 0, len(page.Items))
	for _, u := range page.Items {
		items = append(items, dto.AdminUserFrom(u))
	}
	return response.Paginated(c, domain.Page[dto.AdminUser]{
		Items: items, Page: page.Page, PerPage: page.PerPage,
		Total: page.Total, TotalPages: page.TotalPages,
	})
}

// GetUser returns one account.
func (h *AdminSystem) GetUser(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	u, err := h.users.ByID(c.Context(), id)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminUserFrom(*u))
}

// ListRoles returns the assignable roles.
func (h *AdminSystem) ListRoles(c fiber.Ctx) error {
	roles, err := h.users.Roles(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	out := make([]dto.AdminRole, 0, len(roles))
	for _, role := range roles {
		out = append(out, dto.AdminRoleFrom(role))
	}
	return response.OK(c, out)
}

// CreateUser adds an account.
func (h *AdminSystem) CreateUser(c fiber.Ctx) error {
	var req dto.AdminUserCreateRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	roleIDs, err := idList("role_ids", req.RoleIDs)
	if err != nil {
		return response.Fail(c, err)
	}

	u, err := h.users.Create(c.Context(), user.CreateInput{
		Email:     req.Email,
		Name:      req.Name,
		Password:  req.Password,
		AvatarURL: req.AvatarURL,
		RoleIDs:   roleIDs,
		IsActive:  req.IsActive,
	})
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.AdminUserFrom(*u))
}

// UpdateUser edits an account.
func (h *AdminSystem) UpdateUser(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	var req dto.AdminUserUpdateRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}

	in := user.UpdateInput{
		Name:      req.Name,
		AvatarURL: req.AvatarURL,
		IsActive:  req.IsActive,
	}
	// A nil RoleIDs means "leave the roles alone". Parsing an absent field into
	// an empty slice would strip every role on any partial update.
	if req.RoleIDs != nil {
		roleIDs, err := idList("role_ids", req.RoleIDs)
		if err != nil {
			return response.Fail(c, err)
		}
		in.RoleIDs = roleIDs
	}

	u, err := h.users.Update(c.Context(), actorID(c), id, in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminUserFrom(*u))
}

// SetUserPassword changes an account's password.
func (h *AdminSystem) SetUserPassword(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	var req dto.AdminPasswordRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}

	if err := h.users.SetPassword(c.Context(), actorID(c), id, req.Password); err != nil {
		return response.Fail(c, err)
	}
	// Every session for that account is now revoked, including the caller's own
	// if they changed their own password. Saying so is better than letting them
	// discover it on the next request.
	return noContent(c, "Password changed. Every session for this account has been signed out.")
}

// DeleteUser soft-deletes an account.
func (h *AdminSystem) DeleteUser(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.users.Delete(c.Context(), actorID(c), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Account deleted.")
}

// actorID returns the authenticated caller's ID.
//
// Every mutation that can affect the caller themselves needs it — the lockout
// guards are all phrased as "unless it is you". Taken from the request context,
// never from a body field, which would let anybody claim to be anybody.
func actorID(c fiber.Ctx) uuid.UUID {
	if user := middleware.UserFrom(c); user != nil {
		return user.ID
	}
	return uuidNil
}
