package domain

import (
	"context"
	"io"
	"time"

	"github.com/google/uuid"
)

// Ports are declared here, in the innermost layer, and implemented outward in
// internal/adapter. That inversion is the point: the domain states what it needs,
// and Postgres, Redis, MinIO and GitHub are details that conform to it.
//
// Every method takes a context as its first argument. Not decoration — it carries
// the trace span, the request deadline, and cancellation. A repository call that
// ignores context will keep a database connection busy for a client that hung up
// thirty seconds ago.

// ---------------------------------------------------------------------------
// Transactions
// ---------------------------------------------------------------------------

// UnitOfWork runs fn inside a database transaction, committing on nil and rolling
// back on error or panic.
//
// The repositories handed to fn are transaction-scoped. This exists because
// "create a project and its images atomically" is a use-case concern, and without
// it the use case would have to import a *gorm.DB to manage the transaction —
// which is precisely the leak the architecture is meant to prevent.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(Repos) error) error
}

// Repos is the set of repositories available inside a transaction.
type Repos interface {
	Projects() ProjectRepository
	Blog() BlogRepository
	Comments() CommentRepository
	Users() UserRepository
	Sessions() SessionRepository
	Profile() ProfileRepository
	Media() MediaRepository
	Messages() MessageRepository
	Analytics() AnalyticsRepository
	Settings() SettingsRepository
	Taxonomy() TaxonomyRepository
}

// ---------------------------------------------------------------------------
// Content repositories
// ---------------------------------------------------------------------------

// ProjectRepository persists portfolio projects.
type ProjectRepository interface {
	Create(ctx context.Context, p *Project) error
	Update(ctx context.Context, p *Project) error
	// SoftDelete sets deleted_at. The row stays, so the slug stays reserved
	// under the partial unique index until it is purged.
	SoftDelete(ctx context.Context, id uuid.UUID) error
	Restore(ctx context.Context, id uuid.UUID) error
	// Purge removes the row permanently, freeing the slug.
	Purge(ctx context.Context, id uuid.UUID) error

	ByID(ctx context.Context, id uuid.UUID) (*Project, error)
	BySlug(ctx context.Context, slug string) (*Project, error)
	List(ctx context.Context, f ProjectFilter, p PageRequest) (Page[Project], error)
	// Featured returns published, featured projects for the landing page.
	Featured(ctx context.Context, limit int) ([]Project, error)
	// Slugs returns published slugs for generateStaticParams.
	Slugs(ctx context.Context) ([]string, error)

	// IncrementViews is fire-and-forget from the caller's perspective and must
	// not be part of the read transaction — a page view failing to record is
	// not a reason to fail the page.
	IncrementViews(ctx context.Context, id uuid.UUID) error

	ReplaceImages(ctx context.Context, projectID uuid.UUID, images []ProjectImage) error
	Reorder(ctx context.Context, orderedIDs []uuid.UUID) error
	Count(ctx context.Context, f ProjectFilter) (int64, error)
	// DistinctTech powers the tech filter chips without a separate table.
	DistinctTech(ctx context.Context) ([]string, error)
}

// BlogRepository persists posts.
type BlogRepository interface {
	Create(ctx context.Context, p *BlogPost) error
	Update(ctx context.Context, p *BlogPost) error
	SoftDelete(ctx context.Context, id uuid.UUID) error
	Restore(ctx context.Context, id uuid.UUID) error
	Purge(ctx context.Context, id uuid.UUID) error

	ByID(ctx context.Context, id uuid.UUID) (*BlogPost, error)
	BySlug(ctx context.Context, slug string) (*BlogPost, error)
	List(ctx context.Context, f BlogFilter, p PageRequest) (Page[BlogPost], error)
	Featured(ctx context.Context, limit int) ([]BlogPost, error)
	Latest(ctx context.Context, limit int) ([]BlogPost, error)
	Slugs(ctx context.Context) ([]string, error)

	// Related finds posts sharing tags with the given post.
	Related(ctx context.Context, postID uuid.UUID, limit int) ([]BlogPost, error)

	// SetStatus changes only the status column, for the admin list's quick
	// actions. Separate from Update because a status change must not require the
	// caller to hold — and therefore be able to rewrite — the whole post.
	SetStatus(ctx context.Context, id uuid.UUID, status PostStatus) error

	IncrementViews(ctx context.Context, id uuid.UUID) error
	ReplaceTags(ctx context.Context, postID uuid.UUID, tagIDs []uuid.UUID) error
	Count(ctx context.Context, f BlogFilter) (int64, error)

	// DuePublish returns scheduled posts whose time has arrived, for the
	// publish job.
	DuePublish(ctx context.Context, now time.Time, limit int) ([]BlogPost, error)
	MarkPublished(ctx context.Context, ids []uuid.UUID) error
}

// CommentRepository persists comments.
type CommentRepository interface {
	Create(ctx context.Context, c *Comment) error
	UpdateStatus(ctx context.Context, id uuid.UUID, status CommentStatus) error
	SoftDelete(ctx context.Context, id uuid.UUID) error

	ByID(ctx context.Context, id uuid.UUID) (*Comment, error)
	// ThreadForPost returns approved comments as a one-level tree.
	ThreadForPost(ctx context.Context, postID uuid.UUID) ([]Comment, error)
	List(ctx context.Context, status CommentStatus, p PageRequest) (Page[Comment], error)
	CountPending(ctx context.Context) (int64, error)
	// CountRecentByIPHash supports per-author rate limiting on top of the
	// per-IP middleware, since one IP can host many commenters.
	CountRecentByIPHash(ctx context.Context, ipHash string, since time.Time) (int64, error)
}

// TaxonomyRepository persists categories and tags.
type TaxonomyRepository interface {
	CreateCategory(ctx context.Context, c *Category) error
	UpdateCategory(ctx context.Context, c *Category) error
	DeleteCategory(ctx context.Context, id uuid.UUID) error
	CategoryByID(ctx context.Context, id uuid.UUID) (*Category, error)
	CategoryBySlug(ctx context.Context, kind CategoryKind, slug string) (*Category, error)
	Categories(ctx context.Context, kind CategoryKind) ([]Category, error)

	CreateTag(ctx context.Context, t *BlogTag) error
	UpdateTag(ctx context.Context, t *BlogTag) error
	DeleteTag(ctx context.Context, id uuid.UUID) error
	TagBySlug(ctx context.Context, slug string) (*BlogTag, error)
	Tags(ctx context.Context) ([]BlogTag, error)
	// EnsureTags upserts by slug and returns the resulting IDs, so the editor
	// can type a new tag inline without a separate create step.
	EnsureTags(ctx context.Context, names []string) ([]uuid.UUID, error)
}

// ---------------------------------------------------------------------------
// Auth repositories
// ---------------------------------------------------------------------------

// UserRepository persists accounts and roles.
type UserRepository interface {
	Create(ctx context.Context, u *User) error
	Update(ctx context.Context, u *User) error
	SoftDelete(ctx context.Context, id uuid.UUID) error

	// SetPassword writes a new hash.
	//
	// Separate from Update, and deliberately so: a password change is a distinct
	// action with distinct authorisation, and routing it through the general
	// updater would mean every caller of Update could silently change — or
	// blank — a credential. Update's column list excludes password_hash for the
	// same reason.
	SetPassword(ctx context.Context, id uuid.UUID, hash string) error

	ByID(ctx context.Context, id uuid.UUID) (*User, error)
	ByEmail(ctx context.Context, email string) (*User, error)
	ByGitHubID(ctx context.Context, githubID string) (*User, error)
	ByGoogleID(ctx context.Context, googleID string) (*User, error)
	List(ctx context.Context, p PageRequest) (Page[User], error)

	TouchLastLogin(ctx context.Context, id uuid.UUID, at time.Time) error
	SetRoles(ctx context.Context, userID uuid.UUID, roleIDs []uuid.UUID) error

	Roles(ctx context.Context) ([]Role, error)
	RoleByName(ctx context.Context, name string) (*Role, error)
	// CountAdmins guards against removing the last admin and locking everyone
	// out of the panel.
	CountAdmins(ctx context.Context) (int64, error)
}

// SessionRepository persists refresh-token lineages.
type SessionRepository interface {
	Create(ctx context.Context, s *Session) error
	ByTokenHash(ctx context.Context, hash string) (*Session, error)
	// MarkUsed consumes a token during rotation. Must be atomic with issuing
	// the replacement, or a crash between the two loses the session.
	MarkUsed(ctx context.Context, id uuid.UUID, at time.Time) error
	Revoke(ctx context.Context, id uuid.UUID, at time.Time) error
	// RevokeFamily kills an entire rotation lineage. This is the response to
	// detected token reuse — revoking only the presented token would leave the
	// attacker's already-rotated copy working.
	RevokeFamily(ctx context.Context, familyID uuid.UUID, at time.Time) error
	RevokeAllForUser(ctx context.Context, userID uuid.UUID, at time.Time) error
	ActiveForUser(ctx context.Context, userID uuid.UUID) ([]Session, error)
	// DeleteExpired is called by a periodic sweep.
	DeleteExpired(ctx context.Context, before time.Time) (int64, error)
}

// ---------------------------------------------------------------------------
// Profile, media, messages
// ---------------------------------------------------------------------------

// ProfileRepository persists everything that describes the person.
type ProfileRepository interface {
	SkillGroups(ctx context.Context) ([]SkillGroup, error)
	CreateSkillGroup(ctx context.Context, g *SkillGroup) error
	UpdateSkillGroup(ctx context.Context, g *SkillGroup) error
	DeleteSkillGroup(ctx context.Context, id uuid.UUID) error

	Skills(ctx context.Context) ([]Skill, error)
	CreateSkill(ctx context.Context, s *Skill) error
	UpdateSkill(ctx context.Context, s *Skill) error
	DeleteSkill(ctx context.Context, id uuid.UUID) error
	ReorderSkills(ctx context.Context, orderedIDs []uuid.UUID) error

	Experiences(ctx context.Context) ([]Experience, error)
	ExperienceByID(ctx context.Context, id uuid.UUID) (*Experience, error)
	CreateExperience(ctx context.Context, e *Experience) error
	UpdateExperience(ctx context.Context, e *Experience) error
	DeleteExperience(ctx context.Context, id uuid.UUID) error

	Timeline(ctx context.Context) ([]TimelineEntry, error)
	CreateTimelineEntry(ctx context.Context, t *TimelineEntry) error
	UpdateTimelineEntry(ctx context.Context, t *TimelineEntry) error
	DeleteTimelineEntry(ctx context.Context, id uuid.UUID) error

	Education(ctx context.Context) ([]Education, error)
	CreateEducation(ctx context.Context, e *Education) error
	UpdateEducation(ctx context.Context, e *Education) error
	DeleteEducation(ctx context.Context, id uuid.UUID) error

	// Certificates returns every certificate. Empty is the expected state until
	// real credentials are added — callers must render nothing, not a
	// placeholder.
	Certificates(ctx context.Context) ([]Certificate, error)
	CreateCertificate(ctx context.Context, c *Certificate) error
	UpdateCertificate(ctx context.Context, c *Certificate) error
	DeleteCertificate(ctx context.Context, id uuid.UUID) error

	// Testimonials returns published quotes when publishedOnly is true.
	// Also expected to be empty initially.
	Testimonials(ctx context.Context, publishedOnly bool) ([]Testimonial, error)
	CreateTestimonial(ctx context.Context, t *Testimonial) error
	UpdateTestimonial(ctx context.Context, t *Testimonial) error
	DeleteTestimonial(ctx context.Context, id uuid.UUID) error

	SocialLinks(ctx context.Context, visibleOnly bool) ([]SocialLink, error)
	UpsertSocialLink(ctx context.Context, l *SocialLink) error
	DeleteSocialLink(ctx context.Context, id uuid.UUID) error

	Languages(ctx context.Context) ([]Language, error)
	UpsertLanguage(ctx context.Context, l *Language) error
	DeleteLanguage(ctx context.Context, id uuid.UUID) error

	// TotalExperienceYears is derived from the experience rows rather than
	// stored, so the landing-page counter cannot go stale.
	TotalExperienceYears(ctx context.Context, now time.Time) (float32, error)
}

// MediaRepository persists asset metadata. The bytes live in object storage.
type MediaRepository interface {
	Create(ctx context.Context, m *Media) error
	Update(ctx context.Context, m *Media) error
	SoftDelete(ctx context.Context, id uuid.UUID) error
	ByID(ctx context.Context, id uuid.UUID) (*Media, error)
	ByChecksum(ctx context.Context, checksum string) (*Media, error)
	List(ctx context.Context, f MediaFilter, p PageRequest) (Page[Media], error)
	Count(ctx context.Context, f MediaFilter) (int64, error)
	// Orphaned finds rows nothing references, for the cleanup job. Uploads
	// abandoned mid-flow are normal and would otherwise accumulate forever.
	Orphaned(ctx context.Context, before time.Time, limit int) ([]Media, error)
}

// MessageRepository persists contact submissions.
type MessageRepository interface {
	Create(ctx context.Context, m *Message) error
	Update(ctx context.Context, m *Message) error
	SoftDelete(ctx context.Context, id uuid.UUID) error
	ByID(ctx context.Context, id uuid.UUID) (*Message, error)
	List(ctx context.Context, f MessageFilter, p PageRequest) (Page[Message], error)
	CountUnread(ctx context.Context) (int64, error)
	CountRecentByIPHash(ctx context.Context, ipHash string, since time.Time) (int64, error)
}

// AnalyticsRepository writes events and reads aggregates.
type AnalyticsRepository interface {
	// RecordBatch inserts events in bulk. Ingest is batched because one INSERT
	// per pageview would dominate write load for no benefit.
	RecordBatch(ctx context.Context, events []AnalyticsEvent) error

	Summary(ctx context.Context, r AnalyticsRange) (*AnalyticsSummary, error)
	DashboardStats(ctx context.Context, now time.Time) (*DashboardStats, error)
	TopPages(ctx context.Context, r AnalyticsRange, limit int) ([]LabelledCount, error)

	// EnsurePartitions creates partitions ahead of time. Called at boot and
	// then monthly — an INSERT with no matching partition fails outright, so
	// this must run before the month turns over, not after.
	EnsurePartitions(ctx context.Context, from time.Time, monthsAhead int) error
	DropPartitionsBefore(ctx context.Context, before time.Time) error
}

// SettingsRepository persists editable settings.
type SettingsRepository interface {
	All(ctx context.Context) ([]Setting, error)
	Public(ctx context.Context) (SettingsMap, error)
	Map(ctx context.Context) (SettingsMap, error)
	ByKey(ctx context.Context, key string) (*Setting, error)
	Upsert(ctx context.Context, s *Setting) error
	// UpsertMany applies a batch atomically, so a partially-saved settings
	// form cannot leave the site half-configured.
	UpsertMany(ctx context.Context, settings []Setting) error
}

// ---------------------------------------------------------------------------
// Search
// ---------------------------------------------------------------------------

// SearchResultKind identifies which content type a hit came from.
type SearchResultKind string

const (
	SearchProject SearchResultKind = "project"
	SearchPost    SearchResultKind = "post"
)

// SearchHit is one search result.
type SearchHit struct {
	Kind    SearchResultKind `json:"kind"`
	ID      uuid.UUID        `json:"id"`
	Slug    string           `json:"slug"`
	Title   string           `json:"title"`
	Excerpt string           `json:"excerpt"`
	// Headline is the tsvector-highlighted snippet with <mark> around matches.
	Headline string  `json:"headline"`
	Rank     float32 `json:"rank"`
}

// SearchRepository runs full-text queries across content types.
type SearchRepository interface {
	Search(ctx context.Context, query string, kinds []SearchResultKind, p PageRequest) (Page[SearchHit], error)
	// Suggest powers typeahead using trigram similarity, which tolerates the
	// typos a prefix match would miss.
	Suggest(ctx context.Context, prefix string, limit int) ([]string, error)
}

// ---------------------------------------------------------------------------
// Infrastructure ports
// ---------------------------------------------------------------------------

// Cache is a key/value cache with epoch-based family invalidation.
//
// There is no DeletePattern. SCAN-based invalidation is slow at scale and racy —
// a key written between the scan and the delete survives it. BumpEpoch orphans a
// whole family with one INCR instead, and TTL reclaims the memory.
type Cache interface {
	Get(ctx context.Context, key string, dst any) (found bool, err error)
	Set(ctx context.Context, key string, val any, ttl time.Duration) error
	Delete(ctx context.Context, keys ...string) error

	// Key builds an epoch-namespaced key for a resource family. Part of the port
	// rather than the implementation because callers must not hand-assemble keys:
	// a key built without the current epoch would survive an invalidation and
	// serve stale content forever.
	Key(ctx context.Context, resource, suffix string) (string, error)

	// Epoch returns the current epoch for a resource family.
	Epoch(ctx context.Context, resource string) (int64, error)
	// BumpEpoch invalidates every key in the family.
	BumpEpoch(ctx context.Context, resource string) error

	// Incr supports counters and rate limiting.
	Incr(ctx context.Context, key string, ttl time.Duration) (int64, error)

	// Ping backs the readiness probe.
	Ping(ctx context.Context) error
	Close() error
}

// Denylist tracks revoked token IDs so a stolen access token can be killed
// before its short TTL elapses.
type Denylist interface {
	Add(ctx context.Context, jti string, ttl time.Duration) error
	Contains(ctx context.Context, jti string) (bool, error)
}

// Storage is object storage for media.
type Storage interface {
	// PresignPut returns a direct-to-storage upload grant, so large files never
	// pass through an API worker.
	PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (*PresignedUpload, error)
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	Put(ctx context.Context, key, contentType string, r io.Reader, size int64) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	Exists(ctx context.Context, key string) (bool, error)
	// PublicURL returns the browser-facing URL for an object.
	PublicURL(key string) string
	// Bucket is recorded on every media row, so an asset stays resolvable after
	// the configured bucket changes.
	Bucket() string
	EnsureBucket(ctx context.Context) error
}

// Mailer sends transactional email.
type Mailer interface {
	Send(ctx context.Context, msg EmailMessage) error
}

// EmailMessage is one outbound email.
type EmailMessage struct {
	To      []string
	ReplyTo string
	Subject string
	// TextBody is required; HTMLBody is optional. Text-only is a valid email,
	// HTML-only is not.
	TextBody string
	HTMLBody string
}

// GitHubSource fetches public GitHub activity.
type GitHubSource interface {
	// ContributionCalendar returns the heatmap.
	//
	// This requires the GraphQL v4 API and a token: the REST API cannot return
	// a contribution calendar at all, and anonymous GraphQL requests are
	// rejected outright. Implementations return ErrDegraded when no token is
	// configured, so the caller answers 200 with meta.degraded rather than 5xx.
	ContributionCalendar(ctx context.Context, username string, from, to time.Time) (*ContributionCalendar, error)
	Repositories(ctx context.Context, username string, limit int) ([]Repository, error)
	PinnedRepositories(ctx context.Context, username string) ([]Repository, error)
	LanguageBreakdown(ctx context.Context, username string) ([]LanguageStat, error)
	RecentCommits(ctx context.Context, username string, limit int) ([]Commit, error)
	// RateLimitRemaining exposes the GraphQL point budget for metrics. GraphQL
	// bills by cost, not request count, and a large calendar query is expensive.
	RateLimitRemaining() int
}

// ContributionCalendar is the GitHub contribution heatmap.
type ContributionCalendar struct {
	TotalContributions int                `json:"total_contributions"`
	Weeks              []ContributionWeek `json:"weeks"`
	From               time.Time          `json:"from"`
	To                 time.Time          `json:"to"`
}

// ContributionWeek is one column of the heatmap.
type ContributionWeek struct {
	Days []ContributionDay `json:"days"`
}

// ContributionDay is one cell.
type ContributionDay struct {
	Date  time.Time `json:"date"`
	Count int       `json:"count"`
	// Level is GitHub's own 0–4 bucket, reused so the visual matches GitHub.
	Level int `json:"level"`
}

// Repository is a GitHub repo.
type Repository struct {
	Name          string    `json:"name"`
	FullName      string    `json:"full_name"`
	Description   string    `json:"description"`
	URL           string    `json:"url"`
	HomepageURL   string    `json:"homepage_url"`
	Language      string    `json:"language"`
	LanguageColor string    `json:"language_color"`
	Stars         int       `json:"stars"`
	Forks         int       `json:"forks"`
	Watchers      int       `json:"watchers"`
	OpenIssues    int       `json:"open_issues"`
	Topics        []string  `json:"topics"`
	IsFork        bool      `json:"is_fork"`
	IsArchived    bool      `json:"is_archived"`
	PushedAt      time.Time `json:"pushed_at"`
	CreatedAt     time.Time `json:"created_at"`
}

// LanguageStat is one slice of the language breakdown.
type LanguageStat struct {
	Name    string  `json:"name"`
	Color   string  `json:"color"`
	Bytes   int64   `json:"bytes"`
	Percent float64 `json:"percent"`
}

// Commit is a recent commit.
type Commit struct {
	SHA         string    `json:"sha"`
	Message     string    `json:"message"`
	URL         string    `json:"url"`
	Repository  string    `json:"repository"`
	Additions   int       `json:"additions"`
	Deletions   int       `json:"deletions"`
	CommittedAt time.Time `json:"committed_at"`
}

// Clock is injectable time, so tests can pin "now" instead of sleeping.
type Clock interface {
	Now() time.Time
}

// SystemClock is the production Clock.
type SystemClock struct{}

// Now returns the current UTC time. UTC everywhere: a server whose timezone
// changes must not change how data is interpreted.
func (SystemClock) Now() time.Time { return time.Now().UTC() }
