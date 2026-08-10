package http

import (
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/middleware"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/transport/http/response"
)

// registerRoutes mounts every route.
//
// One function, so the entire URL surface is readable in one screen. Route
// registration scattered across handler constructors is how an API ends up with
// endpoints nobody remembers exposing.
func (s *Server) registerRoutes(d Deps) {
	// ---- operational endpoints, outside /api/v1 ----

	// Metrics is intentionally not under /api/v1: it is not part of the public
	// contract, it is not versioned, and in production the nginx config refuses
	// it from outside the internal network. Prometheus scrapes it directly over
	// the compose network.
	s.app.Get("/metrics", adaptor.HTTPHandler(
		promhttp.HandlerFor(s.metrics.Registry, promhttp.HandlerOpts{
			// Surface collector faults as 500 rather than serving a partial
			// scrape that looks like a metrics drop.
			ErrorHandling: promhttp.HTTPErrorOnError,
		}),
	))

	v1 := s.app.Group("/api/v1")

	// ---- health ----
	health := v1.Group("/health")
	health.Get("/", d.Health.Live)
	health.Get("/ready", d.Health.Ready)

	// ---- global rate limit ----
	//
	// Mounted on /api/v1 rather than at the root, so a Prometheus scrape can never
	// be throttled by visitor traffic. Registered after health for the same reason:
	// a liveness probe that gets a 429 will be interpreted as a dead container and
	// the orchestrator will restart a perfectly healthy service.
	if s.cfg.RateLimit.Enabled {
		v1.Use(middleware.RateLimit(d.Cache, s.log, middleware.RateLimitConfig{
			Name:   "global",
			Max:    s.cfg.RateLimit.Max,
			Window: s.cfg.RateLimit.Window,
		}))
	}

	// ---- authentication ----
	//
	// Sign-in gets the strictest bucket on the service. It is the one endpoint
	// where a successful guess is worth something, so the limit is about
	// credential stuffing rather than about load — and it is per-IP, on top of
	// the global limit, because a stuffing run is many attempts from few sources.
	auth := v1.Group("/auth")

	signInChain := []any{}
	if s.cfg.RateLimit.Enabled {
		signInChain = append(signInChain, middleware.RateLimit(d.Cache, s.log,
			middleware.RateLimitConfig{
				Name:   "signin",
				Max:    s.cfg.RateLimit.AuthMax,
				Window: s.cfg.RateLimit.Window,
			}))
	}
	signInChain = append(signInChain, d.Auth.SignIn)
	auth.Post("/sign-in", signInChain[0], signInChain[1:]...)

	// Refresh is NOT behind RequireAuth: its whole purpose is to run when the
	// access token has expired. It authenticates with the refresh cookie instead.
	auth.Post("/refresh", d.Auth.Refresh)

	// Sign-out IS behind RequireAuth, so the access token's JTI can be
	// denylisted. Without a verified token there is no JTI to revoke, and the
	// token would keep working for the rest of its life.
	authed := auth.Group("", middleware.RequireAuth(d.AuthService, s.log))
	authed.Post("/sign-out", d.Auth.SignOut)
	authed.Post("/sign-out-everywhere", d.Auth.SignOutEverywhere)
	authed.Get("/me", d.Auth.Me)
	authed.Get("/sessions", d.Auth.Sessions)
	authed.Delete("/sessions/:id", d.Auth.RevokeSession)

	// ---- projects ----
	//
	// The static segments are registered BEFORE /:slug. Fiber matches in
	// registration order, so a /:slug registered first would swallow /featured and
	// /filters as if they were project slugs — and the failure is a confusing 404
	// for a route that visibly exists.
	projects := v1.Group("/projects")
	projects.Get("/", d.Project.List)
	projects.Get("/featured", d.Project.Featured)
	projects.Get("/slugs", d.Project.Slugs)
	projects.Get("/filters", d.Project.Filters)
	projects.Get("/:slug", d.Project.BySlug)

	// ---- blog ----
	//
	// Static segments before /:slug, for the same reason as projects: Fiber matches
	// in registration order, so a /:slug registered first would swallow /featured
	// and /slugs as though they were post slugs.
	//
	// The nested routes under /:slug are registered before the bare /:slug so the
	// grouping reads in one block; ordering does not matter between them because
	// their paths have different depths.
	posts := v1.Group("/posts")
	posts.Get("/", d.Blog.List)
	posts.Get("/featured", d.Blog.Featured)
	posts.Get("/latest", d.Blog.Latest)
	posts.Get("/slugs", d.Blog.Slugs)
	posts.Get("/filters", d.Blog.Filters)
	posts.Get("/:slug/related", d.Blog.Related)
	posts.Get("/:slug/comments", d.Comment.Thread)

	// Comment submission gets the contact form's stricter bucket rather than the
	// global one: it is the second unauthenticated write on the public site, and
	// the one an automated spam run will find first.
	//
	// The argument order matters. Fiber v3's Add does
	// `append([]any{handler}, handlers...)`, so the FIRST argument runs first and
	// the variadic ones run after it. A limiter passed in the variadic position
	// sits downstream of a handler that never calls c.Next(), which leaves the
	// endpoint unprotected while looking protected.
	commentChain := []any{}
	if s.cfg.RateLimit.Enabled {
		commentChain = append(commentChain, middleware.RateLimit(d.Cache, s.log,
			middleware.RateLimitConfig{
				Name:   "comment",
				Max:    s.cfg.RateLimit.ContactMax,
				Window: s.cfg.RateLimit.ContactWindow,
			}))
	}
	commentChain = append(commentChain, d.Comment.Submit)
	posts.Post("/:slug/comments", commentChain[0], commentChain[1:]...)

	posts.Get("/:slug", d.Blog.BySlug)

	// ---- profile ----
	v1.Get("/profile", d.Profile.Full)
	v1.Get("/stats", d.Profile.Stats)
	v1.Get("/settings", d.Profile.Settings)

	// ---- github activity ----
	v1.Get("/github/activity", d.GitHub.Activity)

	// ---- contact ----
	//
	// Its own much stricter bucket, on top of the global one. A contact form is the
	// only unauthenticated write on the public site, so it is the only endpoint
	// where abuse costs something real — a full inbox and an SMTP bill.
	//
	// Note the argument order. Fiber v3's Add() does
	// `append([]any{handler}, handlers...)`, so the FIRST argument runs first and the
	// variadic ones run after it. Passing the limiter in the variadic position —
	// `Post(path, handler, limiter)` — registers it downstream of a handler that
	// never calls c.Next(), so it is unreachable and the endpoint is unprotected
	// while looking protected. The limiter goes first; the handler goes last.
	//
	// The parameter type is []any rather than []fiber.Handler, because the same
	// variadic accepts route-scoped config as well as handlers.
	contactChain := []any{}
	if s.cfg.RateLimit.Enabled {
		contactChain = append(contactChain, middleware.RateLimit(d.Cache, s.log,
			middleware.RateLimitConfig{
				Name:   "contact",
				Max:    s.cfg.RateLimit.ContactMax,
				Window: s.cfg.RateLimit.ContactWindow,
			}))
	}
	contactChain = append(contactChain, d.Contact.Submit)
	v1.Post("/contact", contactChain[0], contactChain[1:]...)

	// ---- admin ----
	//
	// Everything below RequireAuth. RequirePermission is applied PER RESOURCE
	// rather than once at the group, because the roles differ by resource: an
	// editor may write posts and must not touch users or settings, and a group-
	// level check could only express the union of those.
	//
	// The permission strings match the arrays seeded into the roles table by the
	// auth migration. An admin holds "*", which domain.User.Can treats as
	// matching everything.
	admin := v1.Group("/admin", middleware.RequireAuth(d.AuthService, s.log))

	// Dashboard and analytics.
	admin.Get("/dashboard", middleware.RequirePermission("analytics:read"), d.AdminSystem.Dashboard)
	admin.Get("/analytics", middleware.RequirePermission("analytics:read"), d.AdminSystem.Analytics)

	// Projects.
	adminProjects := admin.Group("/projects")
	adminProjects.Get("/", middleware.RequirePermission("projects:read"), d.AdminContent.ListProjects)
	adminProjects.Post("/", middleware.RequirePermission("projects:write"), d.AdminContent.CreateProject)
	// The static segment is registered BEFORE /:id, or Fiber matches /reorder as
	// a project id and answers "not a valid id" for a route that exists.
	adminProjects.Post("/reorder", middleware.RequirePermission("projects:write"), d.AdminContent.ReorderProjects)
	adminProjects.Get("/:id", middleware.RequirePermission("projects:read"), d.AdminContent.GetProject)
	adminProjects.Put("/:id", middleware.RequirePermission("projects:write"), d.AdminContent.UpdateProject)
	adminProjects.Delete("/:id", middleware.RequirePermission("projects:write"), d.AdminContent.DeleteProject)
	adminProjects.Post("/:id/restore", middleware.RequirePermission("projects:write"), d.AdminContent.RestoreProject)
	adminProjects.Put("/:id/images", middleware.RequirePermission("projects:write"), d.AdminContent.ReplaceProjectImages)
	// Purge is admin-only, not editor-writable. It is the one content operation
	// with no undo.
	adminProjects.Delete("/:id/purge", middleware.RequireRole(domain.RoleAdmin), d.AdminContent.PurgeProject)

	// Blog.
	adminPosts := admin.Group("/posts")
	adminPosts.Get("/", middleware.RequirePermission("blog:read"), d.AdminContent.ListPosts)
	adminPosts.Post("/", middleware.RequirePermission("blog:write"), d.AdminContent.CreatePost)
	adminPosts.Get("/:id", middleware.RequirePermission("blog:read"), d.AdminContent.GetPost)
	adminPosts.Put("/:id", middleware.RequirePermission("blog:write"), d.AdminContent.UpdatePost)
	adminPosts.Patch("/:id/status", middleware.RequirePermission("blog:write"), d.AdminContent.SetPostStatus)
	adminPosts.Delete("/:id", middleware.RequirePermission("blog:write"), d.AdminContent.DeletePost)
	adminPosts.Post("/:id/restore", middleware.RequirePermission("blog:write"), d.AdminContent.RestorePost)
	adminPosts.Delete("/:id/purge", middleware.RequireRole(domain.RoleAdmin), d.AdminContent.PurgePost)

	// Comments. Moderation is its own permission: an editor who writes posts is
	// not automatically the person who decides which replies appear under them.
	adminComments := admin.Group("/comments")
	adminComments.Get("/", middleware.RequirePermission("comments:read"), d.Comment.AdminList)
	adminComments.Patch("/:id", middleware.RequirePermission("comments:moderate"), d.Comment.Moderate)
	adminComments.Delete("/:id", middleware.RequirePermission("comments:moderate"), d.Comment.Delete)

	// Taxonomy. Filed under content rather than settings, because renaming a
	// category is an editorial act.
	adminCategories := admin.Group("/categories")
	adminCategories.Get("/", middleware.RequirePermission("projects:read"), d.AdminContent.ListCategories)
	adminCategories.Post("/", middleware.RequirePermission("projects:write"), d.AdminContent.CreateCategory)
	adminCategories.Put("/:id", middleware.RequirePermission("projects:write"), d.AdminContent.UpdateCategory)
	adminCategories.Delete("/:id", middleware.RequirePermission("projects:write"), d.AdminContent.DeleteCategory)

	adminTags := admin.Group("/tags")
	adminTags.Get("/", middleware.RequirePermission("blog:read"), d.AdminContent.ListTags)
	adminTags.Post("/", middleware.RequirePermission("blog:write"), d.AdminContent.CreateTag)
	adminTags.Put("/:id", middleware.RequirePermission("blog:write"), d.AdminContent.UpdateTag)
	adminTags.Delete("/:id", middleware.RequirePermission("blog:write"), d.AdminContent.DeleteTag)

	// Media.
	adminMedia := admin.Group("/media")
	adminMedia.Get("/", middleware.RequirePermission("media:read"), d.AdminMedia.List)
	// Static before /:id, again.
	adminMedia.Post("/upload", middleware.RequirePermission("media:write"), d.AdminMedia.RequestUpload)
	adminMedia.Get("/:id", middleware.RequirePermission("media:read"), d.AdminMedia.Get)
	adminMedia.Post("/:id/complete", middleware.RequirePermission("media:write"), d.AdminMedia.CompleteUpload)
	adminMedia.Put("/:id", middleware.RequirePermission("media:write"), d.AdminMedia.Update)
	adminMedia.Delete("/:id", middleware.RequirePermission("media:write"), d.AdminMedia.Delete)

	// Profile: nine sub-resources, all behind one permission. They are edited
	// together, by the same person, on the same screen.
	adminProfile := admin.Group("/profile", middleware.RequirePermission("profile:write"))

	adminProfile.Post("/skill-groups", d.AdminProfile.CreateSkillGroup)
	adminProfile.Put("/skill-groups/:id", d.AdminProfile.UpdateSkillGroup)
	adminProfile.Delete("/skill-groups/:id", d.AdminProfile.DeleteSkillGroup)

	adminProfile.Post("/skills", d.AdminProfile.CreateSkill)
	adminProfile.Post("/skills/reorder", d.AdminProfile.ReorderSkills)
	adminProfile.Put("/skills/:id", d.AdminProfile.UpdateSkill)
	adminProfile.Delete("/skills/:id", d.AdminProfile.DeleteSkill)

	adminProfile.Post("/experiences", d.AdminProfile.CreateExperience)
	adminProfile.Put("/experiences/:id", d.AdminProfile.UpdateExperience)
	adminProfile.Delete("/experiences/:id", d.AdminProfile.DeleteExperience)

	adminProfile.Post("/timeline", d.AdminProfile.CreateTimelineEntry)
	adminProfile.Put("/timeline/:id", d.AdminProfile.UpdateTimelineEntry)
	adminProfile.Delete("/timeline/:id", d.AdminProfile.DeleteTimelineEntry)

	adminProfile.Post("/education", d.AdminProfile.CreateEducation)
	adminProfile.Put("/education/:id", d.AdminProfile.UpdateEducation)
	adminProfile.Delete("/education/:id", d.AdminProfile.DeleteEducation)

	adminProfile.Post("/certificates", d.AdminProfile.CreateCertificate)
	adminProfile.Put("/certificates/:id", d.AdminProfile.UpdateCertificate)
	adminProfile.Delete("/certificates/:id", d.AdminProfile.DeleteCertificate)

	adminProfile.Post("/testimonials", d.AdminProfile.CreateTestimonial)
	adminProfile.Put("/testimonials/:id", d.AdminProfile.UpdateTestimonial)
	adminProfile.Delete("/testimonials/:id", d.AdminProfile.DeleteTestimonial)

	// PUT rather than POST: both are keyed by a natural key — platform, and
	// language name — so there is exactly one GitHub link and one entry for
	// English. An upsert is the honest verb.
	adminProfile.Put("/social-links", d.AdminProfile.UpsertSocialLink)
	adminProfile.Delete("/social-links/:id", d.AdminProfile.DeleteSocialLink)
	adminProfile.Put("/languages", d.AdminProfile.UpsertLanguage)
	adminProfile.Delete("/languages/:id", d.AdminProfile.DeleteLanguage)

	// Inbox.
	adminMessages := admin.Group("/messages")
	adminMessages.Get("/", middleware.RequirePermission("messages:read"), d.AdminSystem.ListMessages)
	adminMessages.Get("/:id", middleware.RequirePermission("messages:read"), d.AdminSystem.GetMessage)
	adminMessages.Patch("/:id", middleware.RequirePermission("messages:read"), d.AdminSystem.TriageMessage)
	adminMessages.Delete("/:id", middleware.RequirePermission("messages:read"), d.AdminSystem.DeleteMessage)

	// Settings and accounts are ADMIN-ONLY by role, not by permission.
	//
	// Both are about who can change the system rather than about content, and the
	// seeded editor role deliberately holds no permission that would reach them —
	// so a role check states the intent directly rather than relying on a
	// permission nobody has been granted.
	adminSettings := admin.Group("/settings", middleware.RequireRole(domain.RoleAdmin))
	adminSettings.Get("/", d.AdminSystem.ListSettings)
	adminSettings.Put("/", d.AdminSystem.UpdateSettings)

	adminUsers := admin.Group("/users", middleware.RequireRole(domain.RoleAdmin))
	adminUsers.Get("/", d.AdminSystem.ListUsers)
	adminUsers.Post("/", d.AdminSystem.CreateUser)
	// Before /:id — "roles" is not a user id.
	adminUsers.Get("/roles", d.AdminSystem.ListRoles)
	adminUsers.Get("/:id", d.AdminSystem.GetUser)
	adminUsers.Put("/:id", d.AdminSystem.UpdateUser)
	adminUsers.Put("/:id/password", d.AdminSystem.SetUserPassword)
	adminUsers.Delete("/:id", d.AdminSystem.DeleteUser)

	// ---- 404 ----
	//
	// A catch-all so an unknown path returns the standard error envelope rather
	// than Fiber's default HTML-ish body. A client parsing `error.code` should
	// never have to special-case "the router didn't match".
	//
	// Registered as All("/*") rather than Use(): a bare Use() mounts at "/", so
	// every 404 would be recorded under route="/" in the metrics — indistinguishable
	// from real homepage traffic. The explicit wildcard gives 404s their own
	// bounded label, which is both honest and still one series rather than one
	// per probed path.
	s.app.All("/*", func(c fiber.Ctx) error {
		return response.Fail(c, domain.ErrNotFound)
	})
}
