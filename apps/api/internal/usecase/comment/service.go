// Package comment holds the blog-comment use cases.
package comment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/cached"
)

// Field limits, enforced before the database sees the value so the error names the
// field instead of surfacing as a 22001 string-too-long.
const (
	maxNameLen  = 100
	maxEmailLen = 320
	maxSiteLen  = 500
	maxBodyLen  = 5_000
	minBodyLen  = 2
)

// perAuthorWindow and perAuthorMax bound how many comments one commenter can leave.
//
// On top of the per-IP middleware rather than instead of it: the middleware bucket
// lives in Redis and resets when Redis restarts, while this counts rows that
// actually landed — which is the number that matters for "has this person already
// posted twenty comments today".
const (
	perAuthorWindow = 24 * time.Hour
	perAuthorMax    = 10
)

// Service handles comment submission and moderation.
type Service struct {
	repo     domain.CommentRepository
	posts    PostLookup
	settings SettingsReader
	cache    domain.Cache
	clock    domain.Clock
	log      *slog.Logger

	salt string
}

// PostLookup is the dependency contract for resolving a post.
//
// Narrowed to one method rather than accepting domain.BlogRepository: this service
// must not be able to publish or delete a post as a side effect of handling a
// comment.
type PostLookup interface {
	BySlug(ctx context.Context, slug string) (*domain.BlogPost, error)
}

// SettingsReader is the dependency contract for reading the feature flag.
type SettingsReader interface {
	Map(ctx context.Context) (domain.SettingsMap, error)
}

// Config is the service's configuration.
type Config struct {
	// Salt anonymises the commenter IP. Shared with the analytics and contact
	// salts: all three are one-way identifiers for abuse control and none is ever
	// reversed.
	Salt string
}

// New constructs the service.
func New(repo domain.CommentRepository, posts PostLookup, settings SettingsReader, cache domain.Cache, clock domain.Clock, log *slog.Logger, cfg Config) *Service {
	return &Service{
		repo:     repo,
		posts:    posts,
		settings: settings,
		cache:    cache,
		clock:    clock,
		log:      log,
		salt:     cfg.Salt,
	}
}

// Enabled reports whether new comments are being accepted.
//
// Read per request through the settings cache, NOT captured at construction. The
// flag is editable from the admin panel, and a boot-time snapshot would mean
// turning comments off requires a redeploy — which is exactly the moment the switch
// is needed, because it is usually being flipped in response to a spam wave.
//
// Failing open. If settings cannot be read, comments stay available: the endpoint
// is still behind rate limiting and every submission still lands in moderation, so
// the cost of being wrong here is a queue entry, whereas failing closed would
// silently disable a working feature during an unrelated outage.
func (s *Service) Enabled(ctx context.Context) bool {
	settings, err := cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceSettings, "map", cached.TTLSettings,
		s.settings.Map,
	)
	if err != nil {
		s.log.Warn("could not read the comments feature flag; leaving comments enabled",
			slog.String("error", err.Error()))
		return true
	}
	return settings.Bool(domain.SettingFeatureComments, true)
}

// Submission is one inbound comment.
type Submission struct {
	PostSlug string
	ParentID string

	Name    string
	Email   string
	Website string
	Body    string

	// RemoteIP and UserAgent come from the transport layer, never from the request
	// body — a client that could set its own IP would defeat the per-author limit
	// by sending a different one each time.
	RemoteIP  string
	UserAgent string
}

// Submit validates and stores a comment, always as pending.
//
// Nothing here can publish. Every comment enters moderation, and the only path to
// visible is an explicit approval — so a bug in the scoring below can make the queue
// noisier but can never put unreviewed text on the site.
func (s *Service) Submit(ctx context.Context, in Submission) (*domain.Comment, error) {
	if !s.Enabled(ctx) {
		return nil, fmt.Errorf("%w: comments are closed", domain.ErrForbidden)
	}

	post, err := s.resolvePost(ctx, in.PostSlug)
	if err != nil {
		return nil, err
	}

	c, err := s.validate(in)
	if err != nil {
		return nil, err
	}
	c.PostID = post.ID

	if err := s.resolveParent(ctx, c, in.ParentID); err != nil {
		return nil, err
	}

	c.IPHash = s.hashIP(in.RemoteIP)
	c.UserAgent = truncate(in.UserAgent, 500)

	if err := s.checkAuthorQuota(ctx, c.IPHash); err != nil {
		return nil, err
	}

	// Scored, then stored either way. A high score routes the comment to the spam
	// tab instead of the pending tab; it never discards it, because the whole
	// premise of a moderated queue is that a human makes the final call.
	score, reason := domain.ScoreSpamCandidate(domain.SpamCandidate{
		Body:    c.Body,
		Website: c.GuestSite,
		// A two-word comment is perfectly normal, so no short-body penalty. The
		// contact form sets one because a two-word enquiry is not.
		MinBodyLen: 0,
	})

	c.Status = domain.CommentPending
	if score >= domain.SpamQuarantineScore {
		c.Status = domain.CommentSpam
		s.log.Info("comment auto-quarantined",
			slog.String("post_slug", post.Slug),
			slog.Int("spam_score", score),
			slog.String("reason", reason))
	}

	if err := s.repo.Create(ctx, c); err != nil {
		return nil, err
	}
	return c, nil
}

// Thread returns a post's approved comments as a one-level tree.
func (s *Service) Thread(ctx context.Context, slug string) ([]domain.Comment, error) {
	post, err := s.resolvePost(ctx, slug)
	if err != nil {
		return nil, err
	}

	return cached.Fetch(ctx, s.cache, s.log,
		cached.ResourceComments, "thread:"+post.ID.String(), cached.TTLContent,
		func(ctx context.Context) ([]domain.Comment, error) {
			return s.repo.ThreadForPost(ctx, post.ID)
		},
	)
}

// Moderate sets a comment's status.
//
// Admin-only; the transport layer gates it. Invalidation covers both families:
// ResourceComments because the thread changed, and ResourceBlog because
// trg_comments_count has just moved the post's comment_count.
func (s *Service) Moderate(ctx context.Context, id uuid.UUID, status domain.CommentStatus) error {
	if !status.Valid() {
		return domain.NewValidationError(domain.FieldError{
			Field:   "status",
			Message: "must be one of pending, approved, spam, rejected",
		})
	}
	if err := s.repo.UpdateStatus(ctx, id, status); err != nil {
		return err
	}
	cached.Invalidate(ctx, s.cache, s.log, cached.ResourceComments, cached.ResourceBlog)
	return nil
}

// Delete soft-deletes a comment.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}
	cached.Invalidate(ctx, s.cache, s.log, cached.ResourceComments, cached.ResourceBlog)
	return nil
}

// PendingCount returns the size of the moderation queue.
func (s *Service) PendingCount(ctx context.Context) (int64, error) {
	return s.repo.CountPending(ctx)
}

// ---------------------------------------------------------------------------
// internals
// ---------------------------------------------------------------------------

// resolvePost loads the post a comment belongs to, enforcing that it is public.
//
// A comment on a draft is refused with 404 rather than 403, matching how the post
// itself answers: a 403 would confirm the slug exists and leak the content pipeline.
func (s *Service) resolvePost(ctx context.Context, slug string) (*domain.BlogPost, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, domain.NewValidationError(domain.FieldError{
			Field: "slug", Message: "is required",
		})
	}

	post, err := s.posts.BySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if post == nil || !post.IsPublic(s.clock.Now()) {
		return nil, domain.ErrNotFound
	}
	return post, nil
}

// resolveParent validates a reply's target.
//
// Enforces the one-level rule the schema deliberately does not: the column allows
// arbitrary depth, and the application is where the depth decision belongs, because
// it is a readability judgement rather than an integrity constraint.
func (s *Service) resolveParent(ctx context.Context, c *domain.Comment, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	parentID, err := uuid.Parse(raw)
	if err != nil {
		return domain.NewValidationError(domain.FieldError{
			Field: "parent_id", Message: "is not a valid id",
		})
	}

	parent, err := s.repo.ByID(ctx, parentID)
	if err != nil {
		return err
	}
	if parent.PostID != c.PostID {
		// Replying across posts would let a comment appear under an article its
		// author never saw.
		return domain.NewValidationError(domain.FieldError{
			Field: "parent_id", Message: "belongs to a different post",
		})
	}
	if parent.ParentID != nil {
		return domain.NewValidationError(domain.FieldError{
			Field:   "parent_id",
			Message: "replies are one level deep; reply to the top-level comment instead",
		})
	}
	if !parent.IsPublic() {
		// The parent is pending, rejected or deleted. Refused as not-found so the
		// response does not reveal that an unapproved comment exists.
		return domain.ErrNotFound
	}

	c.ParentID = &parentID
	return nil
}

// checkAuthorQuota rejects a commenter who has already posted too many.
func (s *Service) checkAuthorQuota(ctx context.Context, ipHash string) error {
	if ipHash == "" {
		return nil
	}
	since := s.clock.Now().Add(-perAuthorWindow)

	n, err := s.repo.CountRecentByIPHash(ctx, ipHash, since)
	if err != nil {
		// A quota check that cannot run must not block a legitimate comment. The
		// per-IP middleware is still in front, so failing open here does not leave
		// the endpoint unprotected.
		s.log.Warn("comment quota check failed; allowing the submission",
			slog.String("error", err.Error()))
		return nil
	}
	if n >= perAuthorMax {
		return fmt.Errorf("%w: %d comments in the last %s", domain.ErrRateLimited, n, perAuthorWindow)
	}
	return nil
}

// hashIP produces a non-reversible commenter identifier.
//
// Salted SHA-256, and the IP itself is never stored. An unsalted hash of an IPv4
// address is trivially reversible — the whole space fits in a rainbow table on a
// laptop — so the salt is what makes this anonymisation rather than obfuscation.
func (s *Service) hashIP(ip string) string {
	if ip == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s.salt + "|" + ip))
	return hex.EncodeToString(sum[:])
}

// validate checks and normalises the submission, collecting every failure so a
// form with three problems reports three problems.
func (s *Service) validate(in Submission) (*domain.Comment, error) {
	ve := domain.NewValidationError()

	name := strings.TrimSpace(in.Name)
	switch {
	case name == "":
		ve.Add("name", "is required")
	case utf8.RuneCountInString(name) > maxNameLen:
		ve.Add("name", fmt.Sprintf("must be at most %d characters", maxNameLen))
	}

	// Email is optional and never published. It exists so a reply can reach the
	// commenter and so repeat contributors are recognisable in the queue.
	email := strings.TrimSpace(strings.ToLower(in.Email))
	if email != "" {
		switch {
		case len(email) > maxEmailLen:
			ve.Add("email", fmt.Sprintf("must be at most %d characters", maxEmailLen))
		case !looksLikeEmail(email):
			ve.Add("email", "must be a valid email address")
		}
	}

	website := strings.TrimSpace(in.Website)
	if website != "" {
		normalised, ok := normaliseWebsite(website)
		if !ok {
			ve.Add("website", "must be an http or https URL")
		} else {
			website = normalised
		}
		if len(website) > maxSiteLen {
			ve.Add("website", fmt.Sprintf("must be at most %d characters", maxSiteLen))
		}
	}

	body := strings.TrimSpace(in.Body)
	switch {
	case body == "":
		ve.Add("body", "is required")
	case utf8.RuneCountInString(body) < minBodyLen:
		ve.Add("body", fmt.Sprintf("must be at least %d characters", minBodyLen))
	case utf8.RuneCountInString(body) > maxBodyLen:
		ve.Add("body", fmt.Sprintf("must be at most %d characters", maxBodyLen))
	}

	if ve.HasErrors() {
		return nil, ve
	}

	return &domain.Comment{
		GuestName:  name,
		GuestEmail: email,
		GuestSite:  website,
		Body:       body,
	}, nil
}

// normaliseWebsite validates a commenter's URL and forces an absolute http(s) form.
//
// The scheme allowlist is the point. A stored `javascript:alert(1)` becomes an href
// the moment the comment is rendered, and a renderer that has to remember to check
// is a renderer that will eventually forget. Rejecting at the boundary means the
// column can only ever hold a navigable URL.
//
// A bare "example.com" is accepted and promoted to https rather than refused —
// that is what people type, and refusing it teaches nothing.
func normaliseWebsite(raw string) (string, bool) {
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", false
	}
	if u.Host == "" || !strings.Contains(u.Host, ".") {
		return "", false
	}
	return u.String(), true
}

// looksLikeEmail is a shape check, matching the contact form's deliberately
// permissive rule. The only real validation of an address is delivering to it.
func looksLikeEmail(s string) bool {
	at := strings.IndexByte(s, '@')
	if at <= 0 || at == len(s)-1 {
		return false
	}
	local, host := s[:at], s[at+1:]
	if strings.ContainsAny(local, " \t\n") || strings.ContainsAny(host, " \t\n@") {
		return false
	}
	dot := strings.LastIndexByte(host, '.')
	return dot > 0 && dot < len(host)-1
}

// truncate caps a string at n bytes without splitting a multi-byte rune, which
// would produce invalid UTF-8 and be rejected outright by a Postgres text column.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := s[:n]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut
}

// AdminList returns a page of comments for moderation.
//
// An empty status lists every state, which is what the moderation queue's "all"
// tab wants. Uncached: a moderator approving a comment must see it move.
func (s *Service) AdminList(ctx context.Context, status domain.CommentStatus, page, perPage int) (domain.Page[domain.Comment], error) {
	if status != "" && !status.Valid() {
		return domain.Page[domain.Comment]{}, domain.NewValidationError(domain.FieldError{
			Field: "status", Message: "must be one of pending, approved, rejected, spam",
		})
	}
	return s.repo.List(ctx, status, domain.NewPageRequest(page, perPage))
}
