package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

/*
Admin DTOs.

Two things separate these from the public ones, and both matter.

They carry MORE: status, sort order, timestamps, the file path of a
repository-sourced post, the spam score of a message. A public DTO omits those
deliberately — an anonymous visitor has no business knowing which posts are
drafts.

They also carry FEWER derived fields. The public DTOs resolve media IDs into
absolute URLs and flatten categories into names, because the site renders them
directly. The admin renders them into a FORM, and a form needs the ID it will
submit back — resolving it to a display string would mean the client had to
reverse the resolution to save.
*/

// ---------------------------------------------------------------------------
// projects
// ---------------------------------------------------------------------------

// AdminProjectRow is one row in the admin project table.
type AdminProjectRow struct {
	ID        string `json:"id"`
	Slug      string `json:"slug"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Status    string `json:"status"`
	Featured  bool   `json:"featured"`
	SortOrder int    `json:"sort_order"`
	Category  string `json:"category,omitempty"`
	ViewCount int64  `json:"view_count"`
	UpdatedAt string `json:"updated_at"`
	// DeletedAt is non-empty for a row in the bin. Present so the table can
	// render it differently rather than the client inferring it from a filter it
	// happened to send.
	DeletedAt string `json:"deleted_at,omitempty"`
}

// AdminProjectRowFrom maps a project to a table row.
func AdminProjectRowFrom(p domain.Project) AdminProjectRow {
	row := AdminProjectRow{
		ID:        p.ID.String(),
		Slug:      p.Slug,
		Title:     p.Title,
		Summary:   p.Summary,
		Status:    string(p.Status),
		Featured:  p.Featured,
		SortOrder: p.SortOrder,
		ViewCount: p.ViewCount,
		UpdatedAt: p.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if p.Category != nil {
		row.Category = p.Category.Name
	}
	if p.DeletedAt != nil {
		row.DeletedAt = p.DeletedAt.UTC().Format(time.RFC3339)
	}
	return row
}

// AdminProject is the full editing payload.
type AdminProject struct {
	AdminProjectRow

	Problem      string `json:"problem"`
	Solution     string `json:"solution"`
	Challenges   string `json:"challenges"`
	Architecture string `json:"architecture"`

	Role      string                 `json:"role"`
	Company   string                 `json:"company"`
	TechStack []string               `json:"tech_stack"`
	Metrics   []domain.ProjectMetric `json:"metrics"`

	CategoryID   *string `json:"category_id"`
	RepoURL      string  `json:"repo_url"`
	LiveURL      string  `json:"live_url"`
	CaseStudyURL string  `json:"case_study_url"`
	CoverImageID *string `json:"cover_image_id"`

	StartedAt *string `json:"started_at"`
	EndedAt   *string `json:"ended_at"`

	MetaTitle       string `json:"meta_title"`
	MetaDescription string `json:"meta_description"`

	Images []AdminProjectImage `json:"images"`
}

// AdminProjectImage is one gallery entry.
type AdminProjectImage struct {
	ID        string `json:"id,omitempty"`
	MediaID   string `json:"media_id"`
	Alt       string `json:"alt"`
	Caption   string `json:"caption"`
	SortOrder int    `json:"sort_order"`
	// URL is resolved for the form's thumbnail. Read-only: the client submits
	// media_id.
	URL string `json:"url,omitempty"`
}

// AdminProjectFrom maps a project to the editing payload.
func AdminProjectFrom(p domain.Project, mediaBaseURL string) AdminProject {
	out := AdminProject{
		AdminProjectRow: AdminProjectRowFrom(p),
		Problem:         p.Problem,
		Solution:        p.Solution,
		Challenges:      p.Challenges,
		Architecture:    p.Architecture,
		Role:            p.Role,
		Company:         p.Company,
		TechStack:       emptyIfNil(p.TechStack),
		Metrics:         p.Metrics,
		RepoURL:         p.RepoURL,
		LiveURL:         p.LiveURL,
		CaseStudyURL:    p.CaseStudyURL,
		MetaTitle:       p.MetaTitle,
		MetaDescription: p.MetaDescription,
		Images:          make([]AdminProjectImage, 0, len(p.Images)),
	}
	out.CategoryID = idString(p.CategoryID)
	out.CoverImageID = idString(p.CoverImageID)
	out.StartedAt = timeString(p.StartedAt)
	out.EndedAt = timeString(p.EndedAt)

	for _, img := range p.Images {
		entry := AdminProjectImage{
			ID:        img.ID.String(),
			MediaID:   img.MediaID.String(),
			Alt:       img.Alt,
			Caption:   img.Caption,
			SortOrder: img.SortOrder,
		}
		if img.Media != nil {
			entry.URL = MediaURL(img.Media.Bucket, img.Media.Key, mediaBaseURL)
		}
		out.Images = append(out.Images, entry)
	}
	return out
}

// AdminProjectRequest is a create or update body.
//
// Every ID is a string, parsed here rather than bound as a uuid.UUID. Fiber's
// binder reports a malformed UUID as a generic bind failure naming no field; a
// string plus an explicit parse produces "category_id is not a valid id", which
// is what a form can put next to the right input.
type AdminProjectRequest struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Summary string `json:"summary"`

	Problem      string `json:"problem"`
	Solution     string `json:"solution"`
	Challenges   string `json:"challenges"`
	Architecture string `json:"architecture"`

	Role      string                 `json:"role"`
	Company   string                 `json:"company"`
	TechStack []string               `json:"tech_stack"`
	Metrics   []domain.ProjectMetric `json:"metrics"`

	CategoryID   string `json:"category_id"`
	RepoURL      string `json:"repo_url"`
	LiveURL      string `json:"live_url"`
	CaseStudyURL string `json:"case_study_url"`
	CoverImageID string `json:"cover_image_id"`

	Status   string `json:"status"`
	Featured bool   `json:"featured"`

	StartedAt string `json:"started_at"`
	EndedAt   string `json:"ended_at"`

	MetaTitle       string `json:"meta_title"`
	MetaDescription string `json:"meta_description"`
}

// AdminProjectImagesRequest replaces a project's gallery.
type AdminProjectImagesRequest struct {
	Images []struct {
		MediaID string `json:"media_id"`
		Alt     string `json:"alt"`
		Caption string `json:"caption"`
	} `json:"images"`
}

// ReorderRequest is the body for every reorder endpoint.
//
// The whole ordered list, not a move instruction. Idempotent, and it has exactly
// one meaning — where "move item 3 to position 1" means whatever the client's
// reconstruction of the list says it means, and two clients doing it at once
// disagree.
type ReorderRequest struct {
	IDs []string `json:"ids"`
}

// ---------------------------------------------------------------------------
// blog
// ---------------------------------------------------------------------------

// AdminPostRow is one row in the admin post table.
type AdminPostRow struct {
	ID       string `json:"id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Excerpt  string `json:"excerpt"`
	Status   string `json:"status"`
	Featured bool   `json:"featured"`

	// Source and Format tell the UI whether this post is editable here at all.
	// A file-sourced post is written in the repository, and the editor renders
	// read-only with a path rather than letting somebody type into a body that
	// will be overwritten by the next sync.
	Source   string `json:"source"`
	Format   string `json:"format"`
	FilePath string `json:"file_path,omitempty"`

	Category       string   `json:"category,omitempty"`
	Tags           []string `json:"tags"`
	ReadingMinutes int      `json:"reading_minutes"`
	ViewCount      int64    `json:"view_count"`
	CommentCount   int      `json:"comment_count"`

	PublishedAt string `json:"published_at,omitempty"`
	UpdatedAt   string `json:"updated_at"`
	DeletedAt   string `json:"deleted_at,omitempty"`
}

// AdminPostRowFrom maps a post to a table row.
func AdminPostRowFrom(p domain.BlogPost) AdminPostRow {
	row := AdminPostRow{
		ID:             p.ID.String(),
		Slug:           p.Slug,
		Title:          p.Title,
		Excerpt:        p.Excerpt,
		Status:         string(p.Status),
		Featured:       p.Featured,
		Source:         string(p.Source),
		Format:         string(p.Format),
		FilePath:       p.FilePath,
		ReadingMinutes: p.ReadingMinutes,
		ViewCount:      p.ViewCount,
		CommentCount:   p.CommentCount,
		Tags:           make([]string, 0, len(p.Tags)),
		UpdatedAt:      p.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if p.Category != nil {
		row.Category = p.Category.Name
	}
	for _, tag := range p.Tags {
		row.Tags = append(row.Tags, tag.Name)
	}
	if p.PublishedAt != nil {
		row.PublishedAt = p.PublishedAt.UTC().Format(time.RFC3339)
	}
	if p.DeletedAt != nil {
		row.DeletedAt = p.DeletedAt.UTC().Format(time.RFC3339)
	}
	return row
}

// AdminPost is the full editing payload.
type AdminPost struct {
	AdminPostRow

	// Body is present ONLY for database-sourced posts.
	//
	// A file-sourced post's body is MDX, which compiles to JavaScript. It is
	// never put on the wire — see the switch in AdminPostFrom. This is the same
	// rule the public DTO enforces, restated here because "the admin is trusted"
	// is precisely the assumption that makes an admin API the softest target.
	Body string `json:"body,omitempty"`

	CategoryID   *string `json:"category_id"`
	CoverImageID *string `json:"cover_image_id"`

	MetaTitle       string `json:"meta_title"`
	MetaDescription string `json:"meta_description"`

	// Editable is false for a file-sourced post, so the UI can disable the form
	// rather than letting somebody discover it on save.
	Editable bool `json:"editable"`
}

// AdminPostFrom maps a post to the editing payload.
func AdminPostFrom(p domain.BlogPost) AdminPost {
	out := AdminPost{
		AdminPostRow:    AdminPostRowFrom(p),
		MetaTitle:       p.MetaTitle,
		MetaDescription: p.MetaDescription,
		Editable:        p.Source == domain.SourceDatabase,
	}
	out.CategoryID = idString(p.CategoryID)
	out.CoverImageID = idString(p.CoverImageID)

	switch p.Source {
	case domain.SourceDatabase:
		out.Body = p.Body
	case domain.SourceFile:
		// Body stays empty and FilePath is already set on the row. The editor
		// shows the path and a link, not a textarea.
	}
	return out
}

// AdminPostRequest is a create or update body.
//
// No source, format or file_path. Those decide whether a body is compiled as
// JavaScript, and an admin-authored post is always Markdown from the database —
// so they are not transmissible, not merely ignored.
type AdminPostRequest struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Excerpt string `json:"excerpt"`
	Body    string `json:"body"`

	CategoryID string `json:"category_id"`
	// Tags is a pointer so "not sent" and "sent empty" are distinguishable: the
	// first leaves the tags alone, the second clears them.
	Tags *[]string `json:"tags"`

	CoverImageID string `json:"cover_image_id"`

	Status      string `json:"status"`
	PublishedAt string `json:"published_at"`
	Featured    bool   `json:"featured"`

	MetaTitle       string `json:"meta_title"`
	MetaDescription string `json:"meta_description"`
}

// AdminStatusRequest is the quick-action body.
type AdminStatusRequest struct {
	Status string `json:"status"`
}

// ---------------------------------------------------------------------------
// media
// ---------------------------------------------------------------------------

// AdminMedia is one asset.
type AdminMedia struct {
	ID           string `json:"id"`
	Key          string `json:"key"`
	URL          string `json:"url"`
	OriginalName string `json:"original_name"`
	MimeType     string `json:"mime_type"`
	Kind         string `json:"kind"`
	SizeBytes    int64  `json:"size_bytes"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Alt          string `json:"alt"`
	Caption      string `json:"caption"`
	BlurDataURL  string `json:"blur_data_url,omitempty"`
	// Verified is false while an upload is in flight. The picker greys those
	// out — selecting one would attach an asset whose bytes may never arrive.
	Verified  bool   `json:"verified"`
	CreatedAt string `json:"created_at"`
}

// AdminMediaFrom maps an asset.
func AdminMediaFrom(m domain.Media, baseURL string) AdminMedia {
	return AdminMedia{
		ID:           m.ID.String(),
		Key:          m.Key,
		URL:          MediaURL(m.Bucket, m.Key, baseURL),
		OriginalName: m.OriginalName,
		MimeType:     m.MimeType,
		Kind:         string(m.Kind),
		SizeBytes:    m.SizeBytes,
		Width:        m.Width,
		Height:       m.Height,
		Alt:          m.Alt,
		Caption:      m.Caption,
		BlurDataURL:  m.BlurDataURL,
		Verified:     m.IsVerified(),
		CreatedAt:    m.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// UploadRequest asks for an upload grant.
type UploadRequest struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	Alt         string `json:"alt"`
	Caption     string `json:"caption"`
}

// UploadGrant is the presigned upload response.
type UploadGrant struct {
	Media AdminMedia `json:"media"`
	// URL is the presigned PUT target. The client PUTs the file here directly —
	// the bytes never pass through the API.
	URL string `json:"url"`
	// Headers must be replayed verbatim on the PUT, or the signature does not
	// verify and storage refuses the upload.
	Headers          map[string]string `json:"headers"`
	ExpiresInSeconds int               `json:"expires_in_seconds"`
	// CompleteURL is where the client confirms once the PUT succeeds. Returned
	// rather than assembled by the client, so the two-step flow stays one
	// contract.
	CompleteURL string `json:"complete_url"`
}

// AdminMediaUpdateRequest edits an asset's human-facing fields.
type AdminMediaUpdateRequest struct {
	Alt     string `json:"alt"`
	Caption string `json:"caption"`
}

// ---------------------------------------------------------------------------
// taxonomy
// ---------------------------------------------------------------------------

// AdminCategory is one category.
type AdminCategory struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	Icon        string `json:"icon"`
	SortOrder   int    `json:"sort_order"`
	ItemCount   int    `json:"item_count"`
}

// AdminCategoryFrom maps a category.
func AdminCategoryFrom(c domain.Category) AdminCategory {
	return AdminCategory{
		ID:          c.ID.String(),
		Slug:        c.Slug,
		Name:        c.Name,
		Description: c.Description,
		Kind:        string(c.Kind),
		Icon:        c.Icon,
		SortOrder:   c.SortOrder,
		ItemCount:   c.ItemCount,
	}
}

// AdminCategoryRequest is a create or update body.
type AdminCategoryRequest struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	Icon        string `json:"icon"`
	SortOrder   int    `json:"sort_order"`
}

// AdminTag is one tag.
type AdminTag struct {
	ID        string `json:"id"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	PostCount int    `json:"post_count"`
}

// AdminTagFrom maps a tag.
func AdminTagFrom(t domain.BlogTag) AdminTag {
	return AdminTag{
		ID:        t.ID.String(),
		Slug:      t.Slug,
		Name:      t.Name,
		Color:     t.Color,
		PostCount: t.PostCount,
	}
}

// AdminTagRequest is a create or update body.
type AdminTagRequest struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// ---------------------------------------------------------------------------
// messages
// ---------------------------------------------------------------------------

// AdminMessage is one contact submission.
//
// The IP hash is present and the IP is not, because the IP was never stored. The
// hash supports abuse triage — "have I seen this sender before?" — without the
// panel holding an address.
type AdminMessage struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
	Company string `json:"company,omitempty"`
	Budget  string `json:"budget,omitempty"`

	Status     string `json:"status"`
	Notes      string `json:"notes"`
	SpamScore  int    `json:"spam_score"`
	SpamReason string `json:"spam_reason,omitempty"`

	IPHash    string `json:"ip_hash,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`
	Referrer  string `json:"referrer,omitempty"`

	// EmailSent is the delivery record. A message can be stored successfully
	// while SMTP fails, and conflating the two loses enquiries silently — so the
	// panel shows which ones never reached an inbox.
	EmailSent  bool   `json:"email_sent"`
	EmailError string `json:"email_error,omitempty"`

	CreatedAt string `json:"created_at"`
}

// AdminMessageFrom maps a message.
func AdminMessageFrom(m domain.Message) AdminMessage {
	return AdminMessage{
		ID:         m.ID.String(),
		Name:       m.Name,
		Email:      m.Email,
		Subject:    m.Subject,
		Body:       m.Body,
		Company:    m.Company,
		Budget:     m.Budget,
		Status:     string(m.Status),
		Notes:      m.Notes,
		SpamScore:  m.SpamScore,
		SpamReason: m.SpamReason,
		IPHash:     m.IPHash,
		UserAgent:  m.UserAgent,
		Referrer:   m.Referrer,
		EmailSent:  m.EmailSent,
		EmailError: m.EmailError,
		CreatedAt:  m.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// AdminTriageRequest updates a message's handling state.
type AdminTriageRequest struct {
	Status string `json:"status"`
	Notes  string `json:"notes"`
}

// ---------------------------------------------------------------------------
// settings
// ---------------------------------------------------------------------------

// AdminSetting is one editable setting.
type AdminSetting struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	Kind        string `json:"kind"`
	Group       string `json:"group"`
	Label       string `json:"label"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
	IsPublic    bool   `json:"is_public"`
}

// AdminSettingFrom maps a setting.
func AdminSettingFrom(s domain.Setting) AdminSetting {
	return AdminSetting{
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

// AdminSettingsRequest is a batch of changes.
type AdminSettingsRequest struct {
	Settings []struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	} `json:"settings"`
}

// ---------------------------------------------------------------------------
// users
// ---------------------------------------------------------------------------

// AdminUser is one account.
//
// No password hash, ever — not even a redacted one. A field that is sometimes a
// hash and sometimes a placeholder is a field somebody eventually logs.
type AdminUser struct {
	ID          string   `json:"id"`
	Email       string   `json:"email"`
	Name        string   `json:"name"`
	AvatarURL   string   `json:"avatar_url,omitempty"`
	Roles       []string `json:"roles"`
	RoleIDs     []string `json:"role_ids"`
	Permissions []string `json:"permissions"`
	IsActive    bool     `json:"is_active"`
	// HasPassword distinguishes an OAuth-only account from one that can sign in
	// with a password, without revealing anything about the credential itself.
	HasPassword bool   `json:"has_password"`
	LastLoginAt string `json:"last_login_at,omitempty"`
	CreatedAt   string `json:"created_at"`
}

// AdminUserFrom maps an account.
func AdminUserFrom(u domain.User) AdminUser {
	// AccountFrom already flattens the roles into a de-duplicated permission set
	// for the sign-in payload. Reusing it keeps one implementation of that rule
	// rather than two that can drift.
	account := AccountFrom(u)

	out := AdminUser{
		ID:          account.ID,
		Email:       account.Email,
		Name:        account.Name,
		AvatarURL:   account.AvatarURL,
		Roles:       account.Roles,
		RoleIDs:     make([]string, 0, len(u.Roles)),
		Permissions: account.Permissions,
		IsActive:    u.IsActive,
		HasPassword: u.PasswordHash != "",
		LastLoginAt: account.LastLoginAt,
		CreatedAt:   u.CreatedAt.UTC().Format(time.RFC3339),
	}
	for _, role := range u.Roles {
		out.RoleIDs = append(out.RoleIDs, role.ID.String())
	}
	return out
}

// AdminRole is one assignable role.
type AdminRole struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

// AdminRoleFrom maps a role.
func AdminRoleFrom(r domain.Role) AdminRole {
	return AdminRole{
		ID:          r.ID.String(),
		Name:        r.Name,
		Description: r.Description,
		Permissions: emptyIfNil(r.Permissions),
	}
}

// AdminUserCreateRequest is a new account.
type AdminUserCreateRequest struct {
	Email     string   `json:"email"`
	Name      string   `json:"name"`
	Password  string   `json:"password"`
	AvatarURL string   `json:"avatar_url"`
	RoleIDs   []string `json:"role_ids"`
	IsActive  bool     `json:"is_active"`
}

// AdminUserUpdateRequest edits an account.
type AdminUserUpdateRequest struct {
	Name      string   `json:"name"`
	AvatarURL string   `json:"avatar_url"`
	IsActive  *bool    `json:"is_active"`
	RoleIDs   []string `json:"role_ids"`
}

// AdminPasswordRequest sets a password.
type AdminPasswordRequest struct {
	Password string `json:"password"`
}

// ---------------------------------------------------------------------------
// shared helpers
// ---------------------------------------------------------------------------

// idString renders an optional ID, so JSON carries null rather than the zero
// UUID. `00000000-0000-0000-0000-000000000000` in a form field is a value the
// client would submit back as if it meant something.
func idString(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}

// timeString renders an optional timestamp as RFC 3339.
func timeString(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// emptyIfNil turns a nil slice into an empty one.
//
// `null` and `[]` are different values to a client: `data.tech_stack.map(...)`
// throws on the first and works on the second, so every list field is serialised
// as an array even when empty.
func emptyIfNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ---------------------------------------------------------------------------
// comments
// ---------------------------------------------------------------------------

// AdminComment is one comment in the moderation queue.
//
// Carries the author's email and IP hash, which the public thread DTO does not.
// The address is what a moderator needs to recognise a repeat commenter or reply
// off-thread; the hash is what identifies an abuser across changed names.
type AdminComment struct {
	ID       string `json:"id"`
	PostID   string `json:"post_id"`
	ParentID string `json:"parent_id,omitempty"`

	// AuthorName is the display name — the account's when the commenter was
	// signed in, the guest name otherwise. AuthorEmail is only ever the guest
	// address: an account holder's email belongs to their account, not to a
	// comment, and copying it here would put it on a screen it has no reason to
	// be on.
	AuthorName    string `json:"author_name"`
	AuthorEmail   string `json:"author_email,omitempty"`
	AuthorWebsite string `json:"author_website,omitempty"`
	// Registered distinguishes a signed-in commenter from a guest, which is the
	// difference between "no email shown because there is none" and "no email
	// shown because it was withheld".
	Registered bool `json:"registered"`

	Body   string `json:"body"`
	Status string `json:"status"`

	IPHash    string `json:"ip_hash,omitempty"`
	UserAgent string `json:"user_agent,omitempty"`

	CreatedAt string `json:"created_at"`
}

// AdminCommentFrom maps a comment for the moderation queue.
func AdminCommentFrom(c domain.Comment) AdminComment {
	out := AdminComment{
		ID:            c.ID.String(),
		PostID:        c.PostID.String(),
		AuthorName:    c.DisplayName(),
		AuthorEmail:   c.GuestEmail,
		AuthorWebsite: c.GuestSite,
		Registered:    c.AuthorID != nil,
		Body:          c.Body,
		Status:        string(c.Status),
		IPHash:        c.IPHash,
		UserAgent:     c.UserAgent,
		CreatedAt:     c.CreatedAt.UTC().Format(time.RFC3339),
	}
	if c.ParentID != nil {
		out.ParentID = c.ParentID.String()
	}
	return out
}
