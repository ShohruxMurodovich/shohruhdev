package handler

import (
	"strings"

	"github.com/gofiber/fiber/v3"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/dto"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/profile"
)

/*
The nine profile resources.

Written out rather than generated, for the same reason the use case is: each has
a different body shape, and a generic handler would need a per-resource decoder
anyway — which is the only part with any content. What IS shared is the reply,
and that goes through the same helpers as every other admin endpoint.

The whole profile is returned by the public GET /profile, so these are all writes
plus the reads the FORMS need. There is no admin list endpoint per sub-resource:
the panel loads the profile once and edits pieces of it.
*/

// AdminProfile serves the profile sub-resource endpoints.
type AdminProfile struct {
	svc *profile.Service
}

// NewAdminProfile constructs the handler.
func NewAdminProfile(svc *profile.Service) *AdminProfile {
	return &AdminProfile{svc: svc}
}

// ---------------------------------------------------------------------------
// request bodies
// ---------------------------------------------------------------------------

type skillGroupBody struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	SortOrder int    `json:"sort_order"`
}

type skillBody struct {
	GroupID         string  `json:"group_id"`
	Name            string  `json:"name"`
	Icon            string  `json:"icon"`
	Level           int     `json:"level"`
	YearsExperience float32 `json:"years_experience"`
	Featured        bool    `json:"featured"`
	SortOrder       int     `json:"sort_order"`
}

type experienceBody struct {
	Company        string   `json:"company"`
	Title          string   `json:"title"`
	Location       string   `json:"location"`
	EmploymentType string   `json:"employment_type"`
	Summary        string   `json:"summary"`
	Highlights     []string `json:"highlights"`
	TechStack      []string `json:"tech_stack"`
	CompanyURL     string   `json:"company_url"`
	CompanyLogoID  string   `json:"company_logo_id"`
	StartedAt      string   `json:"started_at"`
	EndedAt        string   `json:"ended_at"`
	SortOrder      int      `json:"sort_order"`
}

type timelineBody struct {
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	URL         string `json:"url"`
	OccurredAt  string `json:"occurred_at"`
	EndedAt     string `json:"ended_at"`
	IsMilestone bool   `json:"is_milestone"`
	SortOrder   int    `json:"sort_order"`
}

type educationBody struct {
	Institution string `json:"institution"`
	Degree      string `json:"degree"`
	Field       string `json:"field"`
	Location    string `json:"location"`
	Description string `json:"description"`
	Grade       string `json:"grade"`
	StartedAt   string `json:"started_at"`
	EndedAt     string `json:"ended_at"`
	IsExpected  bool   `json:"is_expected"`
	LogoID      string `json:"logo_id"`
	SortOrder   int    `json:"sort_order"`
}

type certificateBody struct {
	Name          string `json:"name"`
	Issuer        string `json:"issuer"`
	Description   string `json:"description"`
	CredentialID  string `json:"credential_id"`
	CredentialURL string `json:"credential_url"`
	IssuedAt      string `json:"issued_at"`
	ExpiresAt     string `json:"expires_at"`
	ImageID       string `json:"image_id"`
	SortOrder     int    `json:"sort_order"`
}

type testimonialBody struct {
	AuthorName       string `json:"author_name"`
	AuthorTitle      string `json:"author_title"`
	AuthorCompany    string `json:"author_company"`
	AuthorURL        string `json:"author_url"`
	AvatarID         string `json:"avatar_id"`
	Quote            string `json:"quote"`
	Rating           int    `json:"rating"`
	RelatedProjectID string `json:"related_project_id"`
	IsPublished      bool   `json:"is_published"`
	Featured         bool   `json:"featured"`
	SortOrder        int    `json:"sort_order"`
	ReceivedAt       string `json:"received_at"`
}

type socialLinkBody struct {
	Platform  string `json:"platform"`
	Label     string `json:"label"`
	URL       string `json:"url"`
	Handle    string `json:"handle"`
	Icon      string `json:"icon"`
	IsPrimary bool   `json:"is_primary"`
	IsVisible bool   `json:"is_visible"`
	SortOrder int    `json:"sort_order"`
}

type languageBody struct {
	Name        string `json:"name"`
	Code        string `json:"code"`
	Proficiency string `json:"proficiency"`
	SortOrder   int    `json:"sort_order"`
}

// ---------------------------------------------------------------------------
// skill groups
// ---------------------------------------------------------------------------

// CreateSkillGroup adds a group.
func (h *AdminProfile) CreateSkillGroup(c fiber.Ctx) error {
	var req skillGroupBody
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	group, err := h.svc.CreateSkillGroup(c.Context(), profile.SkillGroupInput{
		Slug: req.Slug, Name: req.Name, Icon: req.Icon, SortOrder: req.SortOrder,
	})
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.SkillGroupFrom(*group))
}

// UpdateSkillGroup edits a group.
func (h *AdminProfile) UpdateSkillGroup(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	var req skillGroupBody
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	group, err := h.svc.UpdateSkillGroup(c.Context(), id, profile.SkillGroupInput{
		Slug: req.Slug, Name: req.Name, Icon: req.Icon, SortOrder: req.SortOrder,
	})
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.SkillGroupFrom(*group))
}

// DeleteSkillGroup removes a group and cascades its skills.
func (h *AdminProfile) DeleteSkillGroup(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.DeleteSkillGroup(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Skill group deleted, along with the skills inside it.")
}

// ---------------------------------------------------------------------------
// skills
// ---------------------------------------------------------------------------

// CreateSkill adds a skill.
func (h *AdminProfile) CreateSkill(c fiber.Ctx) error {
	in, err := bindSkill(c)
	if err != nil {
		return response.Fail(c, err)
	}
	skill, err := h.svc.CreateSkill(c.Context(), *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.SkillFrom(*skill))
}

// UpdateSkill edits a skill.
func (h *AdminProfile) UpdateSkill(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	in, err := bindSkill(c)
	if err != nil {
		return response.Fail(c, err)
	}
	skill, err := h.svc.UpdateSkill(c.Context(), id, *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.SkillFrom(*skill))
}

func bindSkill(c fiber.Ctx) (*profile.SkillInput, error) {
	var req skillBody
	if err := bindJSON(c, &req); err != nil {
		return nil, err
	}
	groupID, err := optionalID("group_id", req.GroupID)
	if err != nil {
		return nil, err
	}
	in := &profile.SkillInput{
		Name:            req.Name,
		Icon:            req.Icon,
		Level:           req.Level,
		YearsExperience: req.YearsExperience,
		Featured:        req.Featured,
		SortOrder:       req.SortOrder,
	}
	if groupID != nil {
		in.GroupID = *groupID
	}
	// A nil group ID falls through as uuid.Nil, which the use case reports as
	// "group_id is required" — a named field error rather than a foreign-key
	// violation from Postgres.
	return in, nil
}

// DeleteSkill removes a skill.
func (h *AdminProfile) DeleteSkill(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.DeleteSkill(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Skill deleted.")
}

// ReorderSkills sets the display order.
func (h *AdminProfile) ReorderSkills(c fiber.Ctx) error {
	var req dto.ReorderRequest
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	ids, err := idList("ids", req.IDs)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.ReorderSkills(c.Context(), ids); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Order saved.")
}

// ---------------------------------------------------------------------------
// experiences
// ---------------------------------------------------------------------------

// CreateExperience adds a role.
func (h *AdminProfile) CreateExperience(c fiber.Ctx) error {
	in, err := bindExperience(c)
	if err != nil {
		return response.Fail(c, err)
	}
	exp, err := h.svc.CreateExperience(c.Context(), *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.ExperienceFrom(*exp))
}

// UpdateExperience edits a role.
func (h *AdminProfile) UpdateExperience(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	in, err := bindExperience(c)
	if err != nil {
		return response.Fail(c, err)
	}
	exp, err := h.svc.UpdateExperience(c.Context(), id, *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.ExperienceFrom(*exp))
}

func bindExperience(c fiber.Ctx) (*profile.ExperienceInput, error) {
	var req experienceBody
	if err := bindJSON(c, &req); err != nil {
		return nil, err
	}
	logoID, err := optionalID("company_logo_id", req.CompanyLogoID)
	if err != nil {
		return nil, err
	}
	startedAt, err := requiredTime("started_at", req.StartedAt)
	if err != nil {
		return nil, err
	}
	endedAt, err := optionalTime("ended_at", req.EndedAt)
	if err != nil {
		return nil, err
	}
	return &profile.ExperienceInput{
		Company:        req.Company,
		Title:          req.Title,
		Location:       req.Location,
		EmploymentType: req.EmploymentType,
		Summary:        req.Summary,
		Highlights:     req.Highlights,
		TechStack:      req.TechStack,
		CompanyURL:     req.CompanyURL,
		CompanyLogoID:  logoID,
		StartedAt:      startedAt,
		EndedAt:        endedAt,
		SortOrder:      req.SortOrder,
	}, nil
}

// DeleteExperience removes a role.
func (h *AdminProfile) DeleteExperience(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.DeleteExperience(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Experience deleted.")
}

// ---------------------------------------------------------------------------
// timeline
// ---------------------------------------------------------------------------

// CreateTimelineEntry adds an entry.
func (h *AdminProfile) CreateTimelineEntry(c fiber.Ctx) error {
	in, err := bindTimeline(c)
	if err != nil {
		return response.Fail(c, err)
	}
	entry, err := h.svc.CreateTimelineEntry(c.Context(), *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.TimelineEntryFrom(*entry))
}

// UpdateTimelineEntry edits an entry.
func (h *AdminProfile) UpdateTimelineEntry(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	in, err := bindTimeline(c)
	if err != nil {
		return response.Fail(c, err)
	}
	entry, err := h.svc.UpdateTimelineEntry(c.Context(), id, *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.TimelineEntryFrom(*entry))
}

func bindTimeline(c fiber.Ctx) (*profile.TimelineInput, error) {
	var req timelineBody
	if err := bindJSON(c, &req); err != nil {
		return nil, err
	}
	occurredAt, err := requiredTime("occurred_at", req.OccurredAt)
	if err != nil {
		return nil, err
	}
	endedAt, err := optionalTime("ended_at", req.EndedAt)
	if err != nil {
		return nil, err
	}
	return &profile.TimelineInput{
		Kind:        domain.TimelineKind(strings.TrimSpace(req.Kind)),
		Title:       req.Title,
		Subtitle:    req.Subtitle,
		Description: req.Description,
		Icon:        req.Icon,
		URL:         req.URL,
		OccurredAt:  occurredAt,
		EndedAt:     endedAt,
		IsMilestone: req.IsMilestone,
		SortOrder:   req.SortOrder,
	}, nil
}

// DeleteTimelineEntry removes an entry.
func (h *AdminProfile) DeleteTimelineEntry(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.DeleteTimelineEntry(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Timeline entry deleted.")
}

// ---------------------------------------------------------------------------
// education
// ---------------------------------------------------------------------------

// CreateEducation adds a qualification.
func (h *AdminProfile) CreateEducation(c fiber.Ctx) error {
	in, err := bindEducation(c)
	if err != nil {
		return response.Fail(c, err)
	}
	entry, err := h.svc.CreateEducation(c.Context(), *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.EducationFrom(*entry))
}

// UpdateEducation edits a qualification.
func (h *AdminProfile) UpdateEducation(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	in, err := bindEducation(c)
	if err != nil {
		return response.Fail(c, err)
	}
	entry, err := h.svc.UpdateEducation(c.Context(), id, *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.EducationFrom(*entry))
}

func bindEducation(c fiber.Ctx) (*profile.EducationInput, error) {
	var req educationBody
	if err := bindJSON(c, &req); err != nil {
		return nil, err
	}
	logoID, err := optionalID("logo_id", req.LogoID)
	if err != nil {
		return nil, err
	}
	startedAt, err := requiredTime("started_at", req.StartedAt)
	if err != nil {
		return nil, err
	}
	endedAt, err := optionalTime("ended_at", req.EndedAt)
	if err != nil {
		return nil, err
	}
	return &profile.EducationInput{
		Institution: req.Institution,
		Degree:      req.Degree,
		Field:       req.Field,
		Location:    req.Location,
		Description: req.Description,
		Grade:       req.Grade,
		StartedAt:   startedAt,
		EndedAt:     endedAt,
		IsExpected:  req.IsExpected,
		LogoID:      logoID,
		SortOrder:   req.SortOrder,
	}, nil
}

// DeleteEducation removes a qualification.
func (h *AdminProfile) DeleteEducation(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.DeleteEducation(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Education entry deleted.")
}

// ---------------------------------------------------------------------------
// certificates
// ---------------------------------------------------------------------------

// CreateCertificate adds a credential.
func (h *AdminProfile) CreateCertificate(c fiber.Ctx) error {
	in, err := bindCertificate(c)
	if err != nil {
		return response.Fail(c, err)
	}
	cert, err := h.svc.CreateCertificate(c.Context(), *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.CertificateFrom(*cert))
}

// UpdateCertificate edits a credential.
func (h *AdminProfile) UpdateCertificate(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	in, err := bindCertificate(c)
	if err != nil {
		return response.Fail(c, err)
	}
	cert, err := h.svc.UpdateCertificate(c.Context(), id, *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.CertificateFrom(*cert))
}

func bindCertificate(c fiber.Ctx) (*profile.CertificateInput, error) {
	var req certificateBody
	if err := bindJSON(c, &req); err != nil {
		return nil, err
	}
	imageID, err := optionalID("image_id", req.ImageID)
	if err != nil {
		return nil, err
	}
	issuedAt, err := requiredTime("issued_at", req.IssuedAt)
	if err != nil {
		return nil, err
	}
	expiresAt, err := optionalTime("expires_at", req.ExpiresAt)
	if err != nil {
		return nil, err
	}
	return &profile.CertificateInput{
		Name:          req.Name,
		Issuer:        req.Issuer,
		Description:   req.Description,
		CredentialID:  req.CredentialID,
		CredentialURL: req.CredentialURL,
		IssuedAt:      issuedAt,
		ExpiresAt:     expiresAt,
		ImageID:       imageID,
		SortOrder:     req.SortOrder,
	}, nil
}

// DeleteCertificate removes a credential.
func (h *AdminProfile) DeleteCertificate(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.DeleteCertificate(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Certificate deleted.")
}

// ---------------------------------------------------------------------------
// testimonials
// ---------------------------------------------------------------------------

// CreateTestimonial adds a quote.
func (h *AdminProfile) CreateTestimonial(c fiber.Ctx) error {
	in, err := bindTestimonial(c)
	if err != nil {
		return response.Fail(c, err)
	}
	t, err := h.svc.CreateTestimonial(c.Context(), *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.Created(c, dto.TestimonialFrom(*t))
}

// UpdateTestimonial edits a quote.
func (h *AdminProfile) UpdateTestimonial(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	in, err := bindTestimonial(c)
	if err != nil {
		return response.Fail(c, err)
	}
	t, err := h.svc.UpdateTestimonial(c.Context(), id, *in)
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.TestimonialFrom(*t))
}

func bindTestimonial(c fiber.Ctx) (*profile.TestimonialInput, error) {
	var req testimonialBody
	if err := bindJSON(c, &req); err != nil {
		return nil, err
	}
	avatarID, err := optionalID("avatar_id", req.AvatarID)
	if err != nil {
		return nil, err
	}
	projectID, err := optionalID("related_project_id", req.RelatedProjectID)
	if err != nil {
		return nil, err
	}
	receivedAt, err := optionalTime("received_at", req.ReceivedAt)
	if err != nil {
		return nil, err
	}
	return &profile.TestimonialInput{
		AuthorName:       req.AuthorName,
		AuthorTitle:      req.AuthorTitle,
		AuthorCompany:    req.AuthorCompany,
		AuthorURL:        req.AuthorURL,
		AvatarID:         avatarID,
		Quote:            req.Quote,
		Rating:           req.Rating,
		RelatedProjectID: projectID,
		IsPublished:      req.IsPublished,
		Featured:         req.Featured,
		SortOrder:        req.SortOrder,
		ReceivedAt:       receivedAt,
	}, nil
}

// DeleteTestimonial removes a quote.
func (h *AdminProfile) DeleteTestimonial(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.DeleteTestimonial(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Testimonial deleted.")
}

// ---------------------------------------------------------------------------
// social links and languages
// ---------------------------------------------------------------------------

// UpsertSocialLink adds or replaces a link.
//
// PUT rather than POST, and keyed by platform rather than by ID: there is exactly
// one GitHub link, so "create a second one" is not a state the site can render.
func (h *AdminProfile) UpsertSocialLink(c fiber.Ctx) error {
	var req socialLinkBody
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	link, err := h.svc.UpsertSocialLink(c.Context(), profile.SocialLinkInput{
		Platform:  domain.SocialPlatform(strings.TrimSpace(req.Platform)),
		Label:     req.Label,
		URL:       req.URL,
		Handle:    req.Handle,
		Icon:      req.Icon,
		IsPrimary: req.IsPrimary,
		IsVisible: req.IsVisible,
		SortOrder: req.SortOrder,
	})
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.SocialLinkFrom(*link))
}

// DeleteSocialLink removes a link.
func (h *AdminProfile) DeleteSocialLink(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.DeleteSocialLink(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Social link deleted.")
}

// UpsertLanguage adds or replaces a language.
func (h *AdminProfile) UpsertLanguage(c fiber.Ctx) error {
	var req languageBody
	if err := bindJSON(c, &req); err != nil {
		return response.Fail(c, err)
	}
	lang, err := h.svc.UpsertLanguage(c.Context(), profile.LanguageInput{
		Name:        req.Name,
		Code:        req.Code,
		Proficiency: req.Proficiency,
		SortOrder:   req.SortOrder,
	})
	if err != nil {
		return response.Fail(c, err)
	}
	return response.OK(c, dto.LanguageFrom(*lang))
}

// DeleteLanguage removes a language.
func (h *AdminProfile) DeleteLanguage(c fiber.Ctx) error {
	id, err := pathID(c)
	if err != nil {
		return response.Fail(c, err)
	}
	if err := h.svc.DeleteLanguage(c.Context(), id); err != nil {
		return response.Fail(c, err)
	}
	return noContent(c, "Language deleted.")
}
