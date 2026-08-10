// Package analytics records cookieless page events and aggregates them for the
// admin dashboard.
package analytics

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/usecase/cached"
)

/*
Cookieless by construction.

There is no identifier stored on the visitor's device — no cookie, no
localStorage, no fingerprint. A visitor is `sha256(salt + date + ip + user
agent)`, and because the DATE is in the hash, the same person is a different
visitor tomorrow.

That is a real analytical limitation, stated rather than hidden: this cannot
measure returning visitors, and it must not pretend to. What it buys is that the
site needs no consent banner, because it holds nothing that identifies anybody —
the hash is one-way, unsalted lookups are useless without the secret, and the
input it was derived from is never stored.
*/

// Service is the analytics use case.
type Service struct {
	repo  domain.AnalyticsRepository
	cache domain.Cache
	clock domain.Clock
	log   *slog.Logger

	salt string

	// buffer accumulates events between flushes.
	mu     sync.Mutex
	buffer []domain.AnalyticsEvent
}

// Config configures the service.
type Config struct {
	// Salt is the secret in the visitor hash. Without it the hash is a plain
	// digest of an IP and a user agent, which is reversible by anyone willing to
	// enumerate the address space — about four billion cheap hashes.
	Salt string
	// BatchSize is how many events accumulate before a flush.
	BatchSize int
	// FlushInterval bounds how long an event waits when traffic is slow.
	FlushInterval time.Duration
}

// Defaults for the buffer.
const (
	DefaultBatchSize     = 100
	DefaultFlushInterval = 10 * time.Second
)

// New constructs the service.
func New(repo domain.AnalyticsRepository, cache domain.Cache, clock domain.Clock, log *slog.Logger, cfg Config) *Service {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = DefaultBatchSize
	}
	return &Service{
		repo:   repo,
		cache:  cache,
		clock:  clock,
		log:    log,
		salt:   cfg.Salt,
		buffer: make([]domain.AnalyticsEvent, 0, cfg.BatchSize),
	}
}

// Hit is one event as it arrives from the browser.
type Hit struct {
	Kind     domain.EventKind
	Path     string
	Referrer string

	UTMSource   string
	UTMMedium   string
	UTMCampaign string

	DurationMs int
	Metadata   map[string]any

	// From the connection and headers, never the body.
	IP        string
	UserAgent string
	Country   string
	// SessionID is a per-tab value the client generates and keeps in memory. It
	// dies with the tab, which is what keeps it a session marker rather than an
	// identifier.
	SessionID string
}

/*
Record queues an event.

Buffered rather than written straight through. A pageview is the most frequent
write on the site and the least valuable individually — losing the last few
seconds of a buffer to a crash costs nothing anybody will notice, where one
INSERT per view would make the analytics table the busiest writer in the service.

Never returns an error. Analytics is strictly secondary to serving the page, and
a caller that has to handle a failure here is a caller that might decide to fail
the request over it.
*/
func (s *Service) Record(ctx context.Context, hit Hit) {
	if s.repo == nil {
		return
	}

	kind := hit.Kind
	if kind == "" {
		kind = domain.EventPageView
	}
	if !kind.Valid() {
		s.log.Warn("dropped an analytics event with an unknown kind",
			slog.String("kind", string(kind)))
		return
	}

	rawPath := normalisePath(hit.Path)
	if rawPath == "" {
		return
	}

	now := s.clock.Now()
	event := domain.AnalyticsEvent{
		ID:      domain.NewID(),
		Kind:    kind,
		Path:    collapseRoute(rawPath),
		RawPath: rawPath,

		VisitorHash: s.visitorHash(now, hit.IP, hit.UserAgent),
		SessionHash: s.sessionHash(now, hit.SessionID),

		ReferrerHost: referrerHost(hit.Referrer),
		UTMSource:    truncate(hit.UTMSource, 100),
		UTMMedium:    truncate(hit.UTMMedium, 100),
		UTMCampaign:  truncate(hit.UTMCampaign, 100),

		DeviceType: deviceType(hit.UserAgent),
		OS:         osName(hit.UserAgent),
		Browser:    browserName(hit.UserAgent),
		Country:    normaliseCountry(hit.Country),

		Metadata:   hit.Metadata,
		DurationMs: max(hit.DurationMs, 0),
		OccurredAt: now,
	}

	s.mu.Lock()
	s.buffer = append(s.buffer, event)
	full := len(s.buffer) >= cap(s.buffer)
	s.mu.Unlock()

	if full {
		// Flushed on the caller's goroutine, with the caller's context. A
		// detached goroutine here would outlive the request and write with a
		// cancelled context, and spawning one per full buffer under load is how a
		// service accumulates thousands of them.
		s.Flush(ctx)
	}
}

// Flush writes and clears the buffer.
func (s *Service) Flush(ctx context.Context) {
	s.mu.Lock()
	if len(s.buffer) == 0 {
		s.mu.Unlock()
		return
	}
	batch := s.buffer
	s.buffer = make([]domain.AnalyticsEvent, 0, cap(batch))
	s.mu.Unlock()

	if err := s.repo.RecordBatch(ctx, batch); err != nil {
		// Dropped, not retried. Retrying would need a queue that survives the
		// process, and analytics is not worth that machinery — a lost batch is a
		// small gap in a chart.
		s.log.Error("could not write an analytics batch",
			slog.Int("events", len(batch)),
			slog.String("error", err.Error()))
	}
}

// Buffered reports how many events are waiting, for the readiness probe and
// tests.
func (s *Service) Buffered() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.buffer)
}

/*
Run flushes on a ticker until the context ends.

The ticker is what bounds latency when traffic is light: with a batch size of a
hundred and three visitors an hour, an event would otherwise sit in memory for a
day. On shutdown it flushes once more with a DETACHED context — the parent is
already cancelled by then, and using it would guarantee the final batch is lost
at exactly the moment the buffer is fullest.
*/
func (s *Service) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultFlushInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			flushCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			s.Flush(flushCtx)
			return
		case <-ticker.C:
			s.Flush(ctx)
		}
	}
}

// Summary returns the dashboard payload for a range.
//
// Cached for a minute. The dashboard polls, several administrators may have it
// open, and these are the most expensive queries in the service — while a
// visitor count that is sixty seconds stale is indistinguishable from a fresh one.
func (s *Service) Summary(ctx context.Context, days int) (*domain.AnalyticsSummary, error) {
	if days <= 0 {
		days = 30
	}
	if days > maxRangeDays {
		days = maxRangeDays
	}

	rng := domain.LastDays(s.clock.Now(), days)
	return cached.Fetch(ctx, s.cache, s.log, cached.ResourceStats,
		"analytics:"+itoa(days), cached.TTLStats,
		func(ctx context.Context) (*domain.AnalyticsSummary, error) {
			return s.repo.Summary(ctx, rng)
		})
}

// maxRangeDays bounds a summary query. A year of events is a lot of rows to
// aggregate synchronously, and no dashboard panel is readable at that resolution.
const maxRangeDays = 365

// Dashboard returns the headline counters.
func (s *Service) Dashboard(ctx context.Context) (*domain.DashboardStats, error) {
	return cached.Fetch(ctx, s.cache, s.log, cached.ResourceStats,
		"dashboard", cached.TTLStats,
		func(ctx context.Context) (*domain.DashboardStats, error) {
			return s.repo.DashboardStats(ctx, s.clock.Now())
		})
}

// EnsurePartitions creates upcoming partitions. Called at boot and monthly.
func (s *Service) EnsurePartitions(ctx context.Context, monthsAhead int) error {
	return s.repo.EnsurePartitions(ctx, s.clock.Now(), monthsAhead)
}

// DropOldPartitions removes months past the retention window.
func (s *Service) DropOldPartitions(ctx context.Context, retain time.Duration) error {
	return s.repo.DropPartitionsBefore(ctx, s.clock.Now().Add(-retain))
}

// ---------------------------------------------------------------------------
// hashing
// ---------------------------------------------------------------------------

/*
visitorHash identifies a visitor for one day only.

The DATE is part of the input, which is the whole design: the same person hashes
to a different value tomorrow, so nothing here can build a profile across days
even with the salt.

Truncated to the char(64) the column declares — a hex SHA-256 is exactly that, so
this is a shape guarantee rather than a transformation.
*/
func (s *Service) visitorHash(now time.Time, ip, userAgent string) string {
	sum := sha256.Sum256([]byte(
		s.salt + "|" + now.UTC().Format("2006-01-02") + "|" + ip + "|" + userAgent,
	))
	return hex.EncodeToString(sum[:])
}

// sessionHash groups events within one visit.
//
// Empty when the client sent no session ID, and the schema's index on this column
// is partial on `session_hash <> ”` for that reason: hashing the empty string
// would give every session-less event the same non-empty hash, and the bounce
// calculation would treat all of them as one enormous session.
func (s *Service) sessionHash(now time.Time, sessionID string) string {
	if strings.TrimSpace(sessionID) == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(
		s.salt + "|session|" + now.UTC().Format("2006-01-02") + "|" + sessionID,
	))
	return hex.EncodeToString(sum[:])
}

// ---------------------------------------------------------------------------
// normalisation
// ---------------------------------------------------------------------------

// normalisePath keeps the path and discards everything else.
//
// The query string is dropped entirely. It is the most likely place for personal
// data to appear — an email in a share link, a token in a redirect — and no panel
// on the dashboard reads it.
func normalisePath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	// A trailing slash is the same page as none, and counting them separately
	// splits every path's total across two rows.
	if len(raw) > 1 {
		raw = strings.TrimSuffix(raw, "/")
	}
	return truncate(raw, 500)
}

/*
dynamicSegments collapses paths whose last segment is a slug.

Storing only the raw path would make every article its own bucket, so "how much
traffic does the blog get?" would need a LIKE scan. Storing only the collapsed
form would lose which article — which is the one thing the top-content panel is
for. Both are stored, and this produces the collapsed one.
*/
var dynamicSegments = []struct {
	prefix    string
	collapsed string
}{
	{"/blog/", "/blog/:slug"},
	{"/projects/", "/projects/:slug"},
	{"/playground/", "/playground/:tool"},
}

func collapseRoute(path string) string {
	for _, rule := range dynamicSegments {
		if strings.HasPrefix(path, rule.prefix) && len(path) > len(rule.prefix) {
			return rule.collapsed
		}
	}
	return path
}

// referrerHost keeps the host and drops the rest.
//
// A full referrer can carry query parameters containing personal data from the
// OTHER site — a search term, a session token, an email in a newsletter link.
// The host answers every question the dashboard asks.
func referrerHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	raw = strings.TrimPrefix(strings.TrimPrefix(raw, "https://"), "http://")
	if i := strings.IndexAny(raw, "/?#"); i >= 0 {
		raw = raw[:i]
	}
	raw = strings.TrimPrefix(strings.ToLower(raw), "www.")
	// A referrer with a credential or a control character is not a host.
	if strings.ContainsAny(raw, " \t\r\n@") {
		return ""
	}
	return truncate(raw, 255)
}

/*
User-agent classification, deliberately coarse.

Three buckets for device, a handful of names for OS and browser, and nothing
else. No version numbers, no screen size, no font list. Each additional attribute
narrows the population a hash belongs to, and enough of them together identify a
person regardless of whether a cookie was set — which would give back exactly the
property the cookieless design exists to avoid.
*/
var (
	mobileUA = regexp.MustCompile(`(?i)(android|iphone|ipod|windows phone|mobile)`)
	tabletUA = regexp.MustCompile(`(?i)(ipad|tablet|playbook|silk)`)
	botUA    = regexp.MustCompile(`(?i)(bot|crawler|spider|crawling|headless|lighthouse|pingdom|curl/|wget/)`)
)

func deviceType(ua string) string {
	switch {
	case ua == "":
		return ""
	case botUA.MatchString(ua):
		return "bot"
	// Tablet BEFORE mobile: an iPad's user agent contains neither "iphone" nor
	// "mobile" in recent versions, but many Android tablets contain "mobile" and
	// would otherwise be counted as phones.
	case tabletUA.MatchString(ua):
		return "tablet"
	case mobileUA.MatchString(ua):
		return "mobile"
	default:
		return "desktop"
	}
}

func osName(ua string) string {
	lower := strings.ToLower(ua)
	switch {
	case strings.Contains(lower, "windows"):
		return "Windows"
	case strings.Contains(lower, "android"):
		return "Android"
	// iOS before macOS: an iPhone's user agent contains "like Mac OS X".
	case strings.Contains(lower, "iphone"), strings.Contains(lower, "ipad"), strings.Contains(lower, "ipod"):
		return "iOS"
	case strings.Contains(lower, "mac os"):
		return "macOS"
	case strings.Contains(lower, "linux"):
		return "Linux"
	default:
		return ""
	}
}

func browserName(ua string) string {
	lower := strings.ToLower(ua)
	/*
	 ORDER IS EVERYTHING HERE.

	 Edge's user agent contains "Chrome" AND "Safari". Chrome's contains
	 "Safari". Opera's contains both plus "OPR". Every Chromium browser
	 impersonates the ones before it, so the most specific marker has to be
	 tested first — checking for "safari" early would classify most of the web as
	 Safari.
	*/
	switch {
	case strings.Contains(lower, "edg/"):
		return "Edge"
	case strings.Contains(lower, "opr/"), strings.Contains(lower, "opera"):
		return "Opera"
	case strings.Contains(lower, "firefox"):
		return "Firefox"
	case strings.Contains(lower, "chrome"), strings.Contains(lower, "crios"):
		return "Chrome"
	case strings.Contains(lower, "safari"):
		return "Safari"
	default:
		return ""
	}
}

// normaliseCountry pins the value to the char(2) the column declares.
//
// Cloudflare sends CF-IPCountry, which is two letters — except for "XX"
// (unknown) and "T1" (Tor), both of which are two characters and pass through
// fine. Anything else is truncated rather than rejected, because a malformed
// header must not fail an event.
func normaliseCountry(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) != 2 {
		return ""
	}
	for _, c := range code {
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return ""
		}
	}
	return code
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// itoa avoids importing strconv for one cache-key suffix.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
