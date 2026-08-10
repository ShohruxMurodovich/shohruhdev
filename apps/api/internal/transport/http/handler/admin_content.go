package handler

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/middleware"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/blog"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/project"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/taxonomy"
)

// AdminContent serves the project, blog and taxonomy admin endpoints.
type AdminContent struct {
	projects     *project.Service
	posts        *blog.Service
	taxonomy     *taxonomy.Service
	mediaBaseURL string
}

// NewAdminContent constructs the handler.
func NewAdminContent(projects *project.Service, posts *blog.Service, tax *taxonomy.Service, mediaBaseURL string) *AdminContent {
	return &AdminContent{projects: projects, posts: posts, taxonomy: tax, mediaBaseURL: mediaBaseURL}
}

// ---------------------------------------------------------------------------
// projects
// ---------------------------------------------------------------------------

// ListProjects returns a page across every status.
func (h *AdminContent) ListProjects(c fiber.Ctx) error {
	featured, err := queryBool(c, "featured")
	if err != nil {
		return response.Fail(c, err)
	}

	page, err := h.projects.AdminList(c.Context(), project.AdminListQuery{
		Page:           queryInt(c, "page", 0),
		PerPage:        queryInt(c, "per_page", 0),
		Sort:           c.Query("sort"),
		Status:         domain.ProjectStatus(strings.TrimSpace(c.Query("status"))),
		Category:       strings.TrimSpace(c.Query("category")),
		Search:         strings.TrimSpace(c.Query("q")),
		Featured:       featured,
		IncludeDeleted: queryFlag(c, "include_deleted"),
	})
	if err != nil {
		return response.Fail(c, err)
	}

	rows := make([]dto.AdminProjectRow, 0, len(page.Items))
	for _, p := range page.Items {
		rows = append(rows, dto.AdminProjectRowFrom(p))
	}
	return response.Paginated(c, domain.Page[dto.AdminProjectRow]{
		Items: rows, Page: page.Page, PerPage: page.PerPage,
		Total: page.Total, TotalPages: page.TotalPages,
	})
}

// GetProject returns one project for editing.
func (h *AdminContent) GetProject(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	p, err := h.projects.ByID(c.Context(), id)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminProjectFrom(*p, h.mediaBaseURL))
}

// CreateProject adds a project.
func (h *AdminContent) CreateProject(c fiber.Ctx) error {
	in, err := h.bindProject(c)
	if err != nil {
		return response.Fail(c, err)
	}
	p, err := h.projects.Create(c.Context(), *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.AdminProjectFrom(*p, h.mediaBaseURL))
}

// UpdateProject edits a project.
func (h *AdminContent) UpdateProject(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	in, err := h.bindProject(c)
	if err != nil {
		return response.Fail(c, err)
	}
	p, err := h.projects.Update(c.Context(), id, *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminProjectFrom(*p, h.mediaBaseURL))
}

// bindProject maps the request body to a use-case input.
func (h *AdminContent) bindProject(c fiber.Ctx) (*project.WriteInput, error) {
	var req dto.AdminProjectRequest
	if err := bindJSON(c, &req); err != nil {
		return nil, err
	}

	categoryID, err := optionalID("category_id", req.CategoryID)
	if err != nil {
		return nil, err
	}
	coverID, err := optionalID("cover_image_id", req.CoverImageID)
	if err != nil {
		return nil, err
	}
	startedAt, err := optionalTime("started_at", req.StartedAt)
	if err != nil {
		return nil, err
	}
	endedAt, err := optionalTime("ended_at", req.EndedAt)
	if err != nil {
		return nil, err
	}

	return &project.WriteInput{
		Slug:            req.Slug,
		Title:           req.Title,
		Summary:         req.Summary,
		Problem:         req.Problem,
		Solution:        req.Solution,
		Challenges:      req.Challenges,
		Architecture:    req.Architecture,
		Role:            req.Role,
		Company:         req.Company,
		TechStack:       req.TechStack,
		Metrics:         req.Metrics,
		CategoryID:      categoryID,
		RepoURL:         req.RepoURL,
		LiveURL:         req.LiveURL,
		CaseStudyURL:    req.CaseStudyURL,
		CoverImageID:    coverID,
		Status:          domain.ProjectStatus(strings.TrimSpace(req.Status)),
		Featured:        req.Featured,
		StartedAt:       startedAt,
		EndedAt:         endedAt,
		MetaTitle:       req.MetaTitle,
		MetaDescription: req.MetaDescription,
	}, nil
}

// DeleteProject moves a project to the bin.
func (h *AdminContent) DeleteProject(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.projects.Delete(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Project moved to the bin.")
}

// RestoreProject brings a deleted project back.
func (h *AdminContent) RestoreProject(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.projects.Restore(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Project restored.")
}

// PurgeProject deletes a project permanently.
func (h *AdminContent) PurgeProject(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.projects.Purge(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Project deleted permanently.")
}

// ReorderProjects sets the manual order.
func (h *AdminContent) ReorderProjects(c fiber.Ctx) error {
	var req dto.ReorderRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	ids, err := idList("ids", req.IDs)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.projects.Reorder(c.Context(), ids); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Order saved.")
}

// ReplaceProjectImages sets a project's gallery.
func (h *AdminContent) ReplaceProjectImages(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}

	var req dto.AdminProjectImagesRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}

	images := make([]domain.ProjectImage, 0, len(req.Images))
	for i, entry := range req.Images {
		mediaID, err := optionalID("images."+itoa(i)+".media_id", entry.MediaID)
		if err != nil {
			return response.Fail(c, err)
		}
		if mediaID == nil {
			return response.Fail(c, domain.NewValidationError(domain.FieldError{
				Field: "images." + itoa(i) + ".media_id", Message: "is required",
			}))
		}
		images = append(images, domain.ProjectImage{
			MediaID: *mediaID,
			Alt:     entry.Alt,
			Caption: entry.Caption,
		})
	}

	if err := h.projects.ReplaceImages(c.Context(), id, images); err != nil {
		return response.Fail(c, err)
	}

	p, err := h.projects.ByID(c.Context(), id)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminProjectFrom(*p, h.mediaBaseURL))
}

// ---------------------------------------------------------------------------
// blog
// ---------------------------------------------------------------------------

// ListPosts returns a page across every status.
func (h *AdminContent) ListPosts(c fiber.Ctx) error {
	featured, err := queryBool(c, "featured")
	if err != nil {
		return response.Fail(c, err)
	}

	page, err := h.posts.AdminList(c.Context(), blog.AdminListQuery{
		Page:           queryInt(c, "page", 0),
		PerPage:        queryInt(c, "per_page", 0),
		Sort:           c.Query("sort"),
		Status:         domain.PostStatus(strings.TrimSpace(c.Query("status"))),
		Category:       strings.TrimSpace(c.Query("category")),
		Tag:            strings.TrimSpace(c.Query("tag")),
		Search:         strings.TrimSpace(c.Query("q")),
		Featured:       featured,
		IncludeDeleted: queryFlag(c, "include_deleted"),
	})
	if err != nil {
		return response.Fail(c, err)
	}

	rows := make([]dto.AdminPostRow, 0, len(page.Items))
	for _, p := range page.Items {
		rows = append(rows, dto.AdminPostRowFrom(p))
	}
	return response.Paginated(c, domain.Page[dto.AdminPostRow]{
		Items: rows, Page: page.Page, PerPage: page.PerPage,
		Total: page.Total, TotalPages: page.TotalPages,
	})
}

// GetPost returns one post for editing.
func (h *AdminContent) GetPost(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	post, err := h.posts.ByID(c.Context(), id)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminPostFrom(*post))
}

// CreatePost adds a post.
func (h *AdminContent) CreatePost(c fiber.Ctx) error {
	in, err := h.bindPost(c)
	if err != nil {
		return response.Fail(c, err)
	}

	// The author is the authenticated caller, taken from the request context and
	// never from the body. A body-supplied author_id would let one editor publish
	// under another's name.
	var authorID = uuidNil
	if user := middleware.UserFrom(c); user != nil {
		authorID = user.ID
	}

	post, err := h.posts.Create(c.Context(), *in, authorID)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.AdminPostFrom(*post))
}

// UpdatePost edits a post.
func (h *AdminContent) UpdatePost(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	in, err := h.bindPost(c)
	if err != nil {
		return response.Fail(c, err)
	}
	post, err := h.posts.Update(c.Context(), id, *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminPostFrom(*post))
}

func (h *AdminContent) bindPost(c fiber.Ctx) (*blog.WriteInput, error) {
	var req dto.AdminPostRequest
	if err := bindJSON(c, &req); err != nil {
		return nil, err
	}

	categoryID, err := optionalID("category_id", req.CategoryID)
	if err != nil {
		return nil, err
	}
	coverID, err := optionalID("cover_image_id", req.CoverImageID)
	if err != nil {
		return nil, err
	}
	publishedAt, err := optionalTime("published_at", req.PublishedAt)
	if err != nil {
		return nil, err
	}

	in := &blog.WriteInput{
		Slug:            req.Slug,
		Title:           req.Title,
		Excerpt:         req.Excerpt,
		Body:            req.Body,
		CategoryID:      categoryID,
		CoverImageID:    coverID,
		Status:          domain.PostStatus(strings.TrimSpace(req.Status)),
		PublishedAt:     publishedAt,
		Featured:        req.Featured,
		MetaTitle:       req.MetaTitle,
		MetaDescription: req.MetaDescription,
	}
	// The pointer is preserved end to end: nil leaves the tags alone, a non-nil
	// empty slice clears them. Flattening it here would make the two
	// indistinguishable and turn every partial update into a tag wipe.
	if req.Tags != nil {
		in.TagNames = *req.Tags
	}
	return in, nil
}

// SetPostStatus is the list view's quick action.
func (h *AdminContent) SetPostStatus(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	var req dto.AdminStatusRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}

	post, err := h.posts.SetStatus(c.Context(), id, domain.PostStatus(strings.TrimSpace(req.Status)))
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminPostFrom(*post))
}

// DeletePost moves a post to the bin.
func (h *AdminContent) DeletePost(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.posts.Delete(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Post moved to the bin.")
}

// RestorePost brings a deleted post back.
func (h *AdminContent) RestorePost(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.posts.Restore(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Post restored.")
}

// PurgePost deletes a post permanently.
func (h *AdminContent) PurgePost(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.posts.Purge(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Post deleted permanently.")
}

// ---------------------------------------------------------------------------
// taxonomy
// ---------------------------------------------------------------------------

// ListCategories returns every category, optionally filtered by kind.
func (h *AdminContent) ListCategories(c fiber.Ctx) error {
	kind := domain.CategoryKind(strings.TrimSpace(c.Query("kind")))
	categories, err := h.taxonomy.Categories(c.Context(), kind)
	if err != nil {
		return response.Fail(c, err)
	}
	out := make([]dto.AdminCategory, 0, len(categories))
	for _, category := range categories {
		out = append(out, dto.AdminCategoryFrom(category))
	}
	return response.OK(c, out)
}

// CreateCategory adds a category.
func (h *AdminContent) CreateCategory(c fiber.Ctx) error {
	var req dto.AdminCategoryRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	category, err := h.taxonomy.CreateCategory(c.Context(), taxonomy.CategoryInput{
		Slug:        req.Slug,
		Name:        req.Name,
		Description: req.Description,
		Kind:        domain.CategoryKind(strings.TrimSpace(req.Kind)),
		Icon:        req.Icon,
		SortOrder:   req.SortOrder,
	})
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.AdminCategoryFrom(*category))
}

// UpdateCategory edits a category.
func (h *AdminContent) UpdateCategory(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	var req dto.AdminCategoryRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	category, err := h.taxonomy.UpdateCategory(c.Context(), id, taxonomy.CategoryInput{
		Slug:        req.Slug,
		Name:        req.Name,
		Description: req.Description,
		Kind:        domain.CategoryKind(strings.TrimSpace(req.Kind)),
		Icon:        req.Icon,
		SortOrder:   req.SortOrder,
	})
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminCategoryFrom(*category))
}

// DeleteCategory removes a category.
func (h *AdminContent) DeleteCategory(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.taxonomy.DeleteCategory(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Category deleted.")
}

// ListTags returns every tag.
func (h *AdminContent) ListTags(c fiber.Ctx) error {
	tags, err := h.taxonomy.Tags(c.Context())
	if err != nil {
		return response.Fail(c, err)
	}
	out := make([]dto.AdminTag, 0, len(tags))
	for _, tag := range tags {
		out = append(out, dto.AdminTagFrom(tag))
	}
	return response.OK(c, out)
}

// CreateTag adds a tag.
func (h *AdminContent) CreateTag(c fiber.Ctx) error {
	var req dto.AdminTagRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	tag, err := h.taxonomy.CreateTag(c.Context(), taxonomy.TagInput{
		Slug: req.Slug, Name: req.Name, Color: req.Color,
	})
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.AdminTagFrom(*tag))
}

// UpdateTag edits a tag.
func (h *AdminContent) UpdateTag(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	var req dto.AdminTagRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	tag, err := h.taxonomy.UpdateTag(c.Context(), id, taxonomy.TagInput{
		Slug: req.Slug, Name: req.Name, Color: req.Color,
	})
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.AdminTagFrom(*tag))
}

// DeleteTag removes a tag.
func (h *AdminContent) DeleteTag(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.taxonomy.DeleteTag(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Tag deleted.")
}
