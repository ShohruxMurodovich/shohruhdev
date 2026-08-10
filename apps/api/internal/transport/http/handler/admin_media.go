package handler

import (
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/middleware"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/media"
)

// AdminMedia serves the asset-library endpoints.
type AdminMedia struct {
	svc     *media.Service
	baseURL string
}

// NewAdminMedia constructs the handler.
func NewAdminMedia(svc *media.Service, baseURL string) *AdminMedia {
	return &AdminMedia{svc: svc, baseURL: baseURL}
}

// List returns a page of the library.
func (h *AdminMedia) List(c fiber.Ctx) error {
	f := domain.MediaFilter{
		Kind:           domain.MediaKind(strings.TrimSpace(c.Query("kind"))),
		Search:         strings.TrimSpace(c.Query("q")),
		IncludeDeleted: queryFlag(c, "include_deleted"),
	}

	page, err := h.svc.List(c.Context(), f, domain.NewPageRequest(
		queryInt(c, "page", 0), queryInt(c, "per_page", 0),
	))
	if err != nil {
		return response.Fail(c, err)
	}

	items := make([]dto.AdminMedia, 0, len(page.Items))
	for _, m := range page.Items {
		items = append(items, dto.AdminMediaFrom(m, h.baseURL))
	}
	return response.Paginated(c, domain.Page[dto.AdminMedia]{
		Items: items, Page: page.Page, PerPage: page.PerPage,
		Total: page.Total, TotalPages: page.TotalPages,
	})
}

// Get returns one asset.
func (h *AdminMedia) Get(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	m, err := h.svc.ByID(c.Context(), id)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminMediaFrom(*m, h.baseURL))
}

/*
RequestUpload issues a presigned upload grant.

Step one of three. The API validates the declared type and size, records a row,
and hands back a URL the BROWSER will PUT to directly — so a ten-megabyte image
never occupies an API worker for the duration of somebody's upstream.

The response includes the completion URL rather than leaving the client to build
it, so the two-step flow stays a single contract the server owns.
*/
func (h *AdminMedia) RequestUpload(c fiber.Ctx) error {
	var req dto.UploadRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}

	var uploader uuid.UUID
	if user := middleware.UserFrom(c); user != nil {
		uploader = user.ID
	}

	grant, err := h.svc.RequestUpload(c.Context(), media.UploadRequest{
		Filename:    req.Filename,
		ContentType: req.ContentType,
		SizeBytes:   req.SizeBytes,
		Alt:         req.Alt,
		Caption:     req.Caption,
		UploadedBy:  uploader,
	})
	if err != nil {
		return response.Fail(c, err)
	}

	return response.Created(c, dto.UploadGrant{
		Media:            dto.AdminMediaFrom(grant.Media, h.baseURL),
		URL:              grant.Upload.URL,
		Headers:          grant.Upload.Headers,
		ExpiresInSeconds: grant.Upload.ExpiresInSeconds,
		CompleteURL:      "/api/v1/admin/media/" + grant.Media.ID.String() + "/complete",
	})
}

/*
CompleteUpload verifies what landed in the bucket.

Step three, and the security boundary. Everything before it trusted the client's
description of the file; here the bytes are read back and sniffed, and a mismatch
destroys both the object and the row.

A 422 from here means the upload was rejected and is gone — not that it needs
retrying.
*/
func (h *AdminMedia) CompleteUpload(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	m, err := h.svc.CompleteUpload(c.Context(), id)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminMediaFrom(*m, h.baseURL))
}

// Update edits an asset's alt text and caption.
func (h *AdminMedia) Update(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	var req dto.AdminMediaUpdateRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}

	m, err := h.svc.UpdateMetadata(c.Context(), id, req.Alt, req.Caption)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminMediaFrom(*m, h.baseURL))
}

// Delete hides an asset.
//
// The object stays in the bucket: a soft-deleted image may still be referenced by
// a published post, and removing the bytes at the same moment would replace it
// with a broken image on a live page. The sweep removes both once nothing points
// at it.
func (h *AdminMedia) Delete(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.Delete(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Asset removed from the library.")
}
