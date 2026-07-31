// Package github implements domain.GitHubSource over GitHub's GraphQL v4 API.
//
// GraphQL rather than REST for one non-negotiable reason: the contribution calendar
// — the heatmap — is not exposed by the REST API at all, and anonymous GraphQL
// requests are rejected outright. A token is therefore a hard requirement for the
// heatmap, and its absence is reported as domain.ErrDegraded so the endpoint can
// answer 200 with a null payload and the UI can render a skeleton.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/config"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

const (
	graphQLEndpoint = "https://api.github.com/graphql"

	// requestTimeout bounds one API call. GitHub's GraphQL endpoint is usually
	// fast, but the calendar query is expensive and a hung request must not hold
	// a page render open.
	requestTimeout = 10 * time.Second

	// maxResponseBytes caps the response body. A calendar year is roughly 40 KB
	// of JSON; anything approaching a megabyte means something is wrong, and
	// decoding it into memory unbounded would be the wrong response to that.
	maxResponseBytes = 4 << 20
)

// Client talks to GitHub.
type Client struct {
	http  *http.Client
	token string
	log   *slog.Logger

	// rateLimitRemaining is the GraphQL point budget from the last response.
	// Atomic because it is written by whichever request finishes last and read by
	// the metrics sampler on a different goroutine.
	rateLimitRemaining atomic.Int64
}

// New constructs the client. A client without a token still works for everything
// except the calendar, and reports ErrDegraded for that one method.
func New(cfg config.GitHub, log *slog.Logger) *Client {
	return &Client{
		http: &http.Client{
			Timeout: requestTimeout,
			// Explicit transport rather than http.DefaultTransport: the default
			// is shared process-wide, so tuning it here would silently change
			// connection behaviour for every other outbound call.
			Transport: &http.Transport{
				MaxIdleConns:        10,
				MaxIdleConnsPerHost: 4,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		token: cfg.Token,
		log:   log,
	}
}

var _ domain.GitHubSource = (*Client)(nil)

// HasToken reports whether authenticated calls are possible.
func (c *Client) HasToken() bool { return c.token != "" }

// RateLimitRemaining exposes the GraphQL point budget for metrics.
//
// GraphQL bills by query cost, not request count, so "requests remaining" is the
// wrong mental model — one calendar query costs more than a dozen small ones.
func (c *Client) RateLimitRemaining() int { return int(c.rateLimitRemaining.Load()) }

// ContributionCalendar returns the heatmap for a date window.
func (c *Client) ContributionCalendar(ctx context.Context, username string, from, to time.Time) (*domain.ContributionCalendar, error) {
	if !c.HasToken() {
		return nil, fmt.Errorf("%w: the contribution calendar requires a GitHub token (GITHUB_TOKEN, scope read:user)", domain.ErrDegraded)
	}

	var resp calendarResponse
	err := c.query(ctx, calendarQuery, map[string]any{
		"login": username,
		// RFC3339 — GitHub's DateTime scalar. A plain date is rejected.
		"from": from.UTC().Format(time.RFC3339),
		"to":   to.UTC().Format(time.RFC3339),
	}, &resp)
	if err != nil {
		return nil, err
	}

	cal := resp.User.ContributionsCollection.ContributionCalendar
	out := &domain.ContributionCalendar{
		TotalContributions: cal.TotalContributions,
		Weeks:              make([]domain.ContributionWeek, 0, len(cal.Weeks)),
		From:               from.UTC(),
		To:                 to.UTC(),
	}

	for _, w := range cal.Weeks {
		week := domain.ContributionWeek{Days: make([]domain.ContributionDay, 0, len(w.ContributionDays))}
		for _, d := range w.ContributionDays {
			date, err := time.Parse("2006-01-02", d.Date)
			if err != nil {
				// One unparseable date must not discard the whole year. Skipping
				// the cell leaves a gap; failing leaves an empty heatmap.
				c.log.Warn("skipping contribution day with unparseable date",
					slog.String("date", d.Date))
				continue
			}
			week.Days = append(week.Days, domain.ContributionDay{
				Date:  date,
				Count: d.ContributionCount,
				Level: levelFromColorName(d.ContributionLevel),
			})
		}
		out.Weeks = append(out.Weeks, week)
	}
	return out, nil
}

// Repositories returns public, non-fork repositories, most recently pushed first.
func (c *Client) Repositories(ctx context.Context, username string, limit int) ([]domain.Repository, error) {
	if !c.HasToken() {
		return nil, fmt.Errorf("%w: repository listing requires a GitHub token", domain.ErrDegraded)
	}
	if limit <= 0 || limit > 100 {
		// 100 is GraphQL's hard page ceiling, not a preference.
		limit = 20
	}

	var resp repositoriesResponse
	if err := c.query(ctx, repositoriesQuery, map[string]any{
		"login": username,
		"limit": limit,
	}, &resp); err != nil {
		return nil, err
	}

	out := make([]domain.Repository, 0, len(resp.User.Repositories.Nodes))
	for _, n := range resp.User.Repositories.Nodes {
		out = append(out, n.toDomain())
	}
	return out, nil
}

// PinnedRepositories returns the repositories pinned on the profile.
//
// Worth its own call: pinned repositories are a deliberate editorial choice, which
// makes them a better default for an /opensource page than "most recently pushed".
func (c *Client) PinnedRepositories(ctx context.Context, username string) ([]domain.Repository, error) {
	if !c.HasToken() {
		return nil, fmt.Errorf("%w: pinned repositories require a GitHub token", domain.ErrDegraded)
	}

	var resp pinnedResponse
	if err := c.query(ctx, pinnedQuery, map[string]any{"login": username}, &resp); err != nil {
		return nil, err
	}

	out := make([]domain.Repository, 0, len(resp.User.PinnedItems.Nodes))
	for _, n := range resp.User.PinnedItems.Nodes {
		// PinnedItems can contain gists, which arrive as empty repository nodes.
		if n.Name == "" {
			continue
		}
		out = append(out, n.toDomain())
	}
	return out, nil
}

// LanguageBreakdown aggregates bytes-per-language across public repositories.
func (c *Client) LanguageBreakdown(ctx context.Context, username string) ([]domain.LanguageStat, error) {
	if !c.HasToken() {
		return nil, fmt.Errorf("%w: language breakdown requires a GitHub token", domain.ErrDegraded)
	}

	var resp languagesResponse
	if err := c.query(ctx, languagesQuery, map[string]any{"login": username}, &resp); err != nil {
		return nil, err
	}

	type acc struct {
		color string
		bytes int64
	}
	totals := make(map[string]*acc)
	var grand int64

	for _, repo := range resp.User.Repositories.Nodes {
		for _, edge := range repo.Languages.Edges {
			name := edge.Node.Name
			if name == "" {
				continue
			}
			if totals[name] == nil {
				totals[name] = &acc{color: edge.Node.Color}
			}
			totals[name].bytes += edge.Size
			grand += edge.Size
		}
	}

	out := make([]domain.LanguageStat, 0, len(totals))
	for name, a := range totals {
		stat := domain.LanguageStat{Name: name, Color: a.color, Bytes: a.bytes}
		if grand > 0 {
			stat.Percent = float64(a.bytes) / float64(grand) * 100
		}
		out = append(out, stat)
	}

	// Descending by size, so the chart reads largest-first without the caller
	// having to know that.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Bytes > out[j-1].Bytes; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// RecentCommits returns recent commits to the default branch of the most recently
// pushed repositories.
func (c *Client) RecentCommits(ctx context.Context, username string, limit int) ([]domain.Commit, error) {
	if !c.HasToken() {
		return nil, fmt.Errorf("%w: recent commits require a GitHub token", domain.ErrDegraded)
	}
	if limit <= 0 || limit > 50 {
		limit = 10
	}

	var resp commitsResponse
	if err := c.query(ctx, commitsQuery, map[string]any{
		"login": username,
		// Repository count is separate from commit count: commits are gathered
		// across several repositories and then trimmed, because the newest commit
		// overall may not be in the newest repository.
		"repos":   5,
		"commits": limit,
	}, &resp); err != nil {
		return nil, err
	}

	out := make([]domain.Commit, 0, limit)
	for _, repo := range resp.User.Repositories.Nodes {
		if repo.DefaultBranchRef == nil {
			// An empty repository has no default branch. Normal, not an error.
			continue
		}
		for _, node := range repo.DefaultBranchRef.Target.History.Nodes {
			committed, err := time.Parse(time.RFC3339, node.CommittedDate)
			if err != nil {
				continue
			}
			out = append(out, domain.Commit{
				SHA: node.OID,
				// First line only. A commit body can be paragraphs, and this
				// renders in a one-line list.
				Message:     firstLine(node.Message),
				URL:         node.URL,
				Repository:  repo.NameWithOwner,
				Additions:   node.Additions,
				Deletions:   node.Deletions,
				CommittedAt: committed,
			})
		}
	}

	// Newest first across all repositories, then trimmed.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].CommittedAt.After(out[j-1].CommittedAt); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// transport
// ---------------------------------------------------------------------------

// query executes one GraphQL request and decodes it into out.
func (c *Client) query(ctx context.Context, query string, variables map[string]any, out any) error {
	payload, err := json.Marshal(map[string]any{
		"query":     query,
		"variables": variables,
	})
	if err != nil {
		return fmt.Errorf("github: marshal query: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, graphQLEndpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("github: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "shohruhdev.uz")

	resp, err := c.http.Do(req)
	if err != nil {
		// A network failure to an optional upstream is a degradation, not a
		// server fault: the rest of the page is fine.
		return fmt.Errorf("%w: github request failed: %w", domain.ErrDegraded, err)
	}
	defer func() { _ = resp.Body.Close() }()

	c.recordRateLimit(resp.Header)

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: read github response: %w", domain.ErrDegraded, err)
	}

	if resp.StatusCode != http.StatusOK {
		// 401 means the token is missing a scope or has been revoked. Logged with
		// the status because an expired PAT looks exactly like a network problem
		// from the UI's side, and the two need different fixes.
		c.log.Error("github api returned an error status",
			slog.Int("status", resp.StatusCode),
			slog.String("body", truncateForLog(string(body))))
		return fmt.Errorf("%w: github returned %d", domain.ErrDegraded, resp.StatusCode)
	}

	// GraphQL answers 200 with an errors array. A response that is 200 but carries
	// errors and a null data field is the single most common way a GraphQL client
	// silently returns empty results.
	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("%w: decode github response: %w", domain.ErrDegraded, err)
	}

	if len(envelope.Errors) > 0 {
		messages := make([]string, 0, len(envelope.Errors))
		for _, e := range envelope.Errors {
			messages = append(messages, e.Type+": "+e.Message)
		}
		joined := strings.Join(messages, "; ")
		c.log.Error("github graphql returned errors", slog.String("errors", joined))
		return fmt.Errorf("%w: github graphql: %s", domain.ErrDegraded, joined)
	}

	if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return fmt.Errorf("%w: github returned no data", domain.ErrDegraded)
	}

	if err := json.Unmarshal(envelope.Data, out); err != nil {
		return fmt.Errorf("%w: decode github data: %w", domain.ErrDegraded, err)
	}
	return nil
}

func (c *Client) recordRateLimit(h http.Header) {
	if v := h.Get("X-RateLimit-Remaining"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			c.rateLimitRemaining.Store(n)
		}
	}
}

// levelFromColorName maps GitHub's contribution level enum to its own 0–4 bucket,
// so the rendered heatmap matches what GitHub shows.
func levelFromColorName(level string) int {
	switch level {
	case "NONE":
		return 0
	case "FIRST_QUARTILE":
		return 1
	case "SECOND_QUARTILE":
		return 2
	case "THIRD_QUARTILE":
		return 3
	case "FOURTH_QUARTILE":
		return 4
	default:
		return 0
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

// truncateForLog caps an upstream error body. A GitHub HTML error page is
// kilobytes of markup, and none of it belongs in a log line.
func truncateForLog(s string) string {
	const limit = 500
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}
