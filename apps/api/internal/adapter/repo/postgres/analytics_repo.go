package postgres

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/adapter/repo/postgres/model"
	"github.com/ShohruxMurodovich/shohruhdev/apps/api/internal/domain"
)

// AnalyticsRepo implements domain.AnalyticsRepository against the partitioned
// events table.
type AnalyticsRepo struct {
	db *gorm.DB
}

// NewAnalyticsRepo constructs the repository.
func NewAnalyticsRepo(db *gorm.DB) *AnalyticsRepo { return &AnalyticsRepo{db: db} }

var _ domain.AnalyticsRepository = (*AnalyticsRepo)(nil)

/*
RecordBatch inserts events in bulk.

One INSERT per pageview would dominate the write load of the whole service for no
analytical gain: a batch of two hundred costs one round trip and one WAL flush
where two hundred singles cost two hundred of each.

CreateInBatches rather than a single multi-row INSERT, because a batch arriving
from a long-running collector can be arbitrarily large and Postgres has a hard
limit of 65535 bind parameters per statement. At roughly twenty columns per row
that ceiling is around three thousand rows, and exceeding it fails the whole
batch — so the chunk size is set well below it rather than discovered in
production.
*/
func (r *AnalyticsRepo) RecordBatch(ctx context.Context, events []domain.AnalyticsEvent) error {
	if len(events) == 0 {
		return nil
	}

	rows := make([]model.AnalyticsEvent, 0, len(events))
	for _, event := range events {
		rows = append(rows, model.AnalyticsEventFromDomain(event))
	}

	const chunkSize = 500
	if err := r.db.WithContext(ctx).CreateInBatches(&rows, chunkSize).Error; err != nil {
		return translate(err)
	}
	return nil
}

// Summary aggregates the dashboard payload for a range.
//
// Several queries rather than one. A single statement computing totals, two time
// series and six top-N panels would need as many CTEs and scan the range once per
// branch anyway — while being unreadable and impossible to change one panel of.
func (r *AnalyticsRepo) Summary(ctx context.Context, rng domain.AnalyticsRange) (*domain.AnalyticsSummary, error) {
	out := &domain.AnalyticsSummary{Range: rng}

	type totals struct {
		Views    int64
		Visitors int64
		Sessions int64
		AvgMs    *float64
	}
	var t totals
	err := r.db.WithContext(ctx).
		Raw(`
			SELECT
				count(*)                                          AS views,
				count(DISTINCT visitor_hash)                      AS visitors,
				count(DISTINCT session_hash) FILTER (WHERE session_hash <> '') AS sessions,
				avg(NULLIF(duration_ms, 0))                       AS avg_ms
			FROM analytics_events
			WHERE occurred_at >= ? AND occurred_at < ? AND kind = ?
		`, rng.From, rng.To, domain.EventPageView).
		Scan(&t).Error
	if err != nil {
		return nil, translate(err)
	}

	out.TotalViews = t.Views
	out.UniqueVisitors = t.Visitors
	out.TotalSessions = t.Sessions
	if t.AvgMs != nil {
		out.AvgDurationMs = int64(*t.AvgMs)
	}

	/*
	 Bounce rate over SESSIONS, counting single-event sessions.

	 Without cross-day identity there is no way to compute the classical
	 definition, and the domain type says so in its own comment. This is the
	 honest approximation: a visit that produced exactly one event.
	*/
	if out.TotalSessions > 0 {
		var bounced int64
		err := r.db.WithContext(ctx).
			Raw(`
				SELECT count(*) FROM (
					SELECT session_hash
					FROM analytics_events
					WHERE occurred_at >= ? AND occurred_at < ?
					  AND session_hash <> ''
					GROUP BY session_hash
					HAVING count(*) = 1
				) single_event_sessions
			`, rng.From, rng.To).
			Scan(&bounced).Error
		if err != nil {
			return nil, translate(err)
		}
		out.BounceRate = float64(bounced) / float64(out.TotalSessions)
	}

	if out.ViewsSeries, err = r.series(ctx, rng, "count(*)"); err != nil {
		return nil, err
	}
	if out.VisitorsSeries, err = r.series(ctx, rng, "count(DISTINCT visitor_hash)"); err != nil {
		return nil, err
	}

	panels := []struct {
		target *[]domain.LabelledCount
		column string
		where  string
	}{
		{&out.TopPages, "raw_path", "raw_path <> ''"},
		{&out.TopReferrers, "referrer_host", "referrer_host <> ''"},
		{&out.TopCountries, "country", "country <> ''"},
		{&out.Devices, "device_type", "device_type <> ''"},
		{&out.Browsers, "browser", "browser <> ''"},
	}
	for _, panel := range panels {
		counts, err := r.topBy(ctx, rng, panel.column, panel.where, topPanelLimit)
		if err != nil {
			return nil, err
		}
		*panel.target = counts
	}

	// Tool usage lives in the metadata document rather than a column, because it
	// applies to one event kind out of five and a column would be null for the
	// other four.
	tools, err := r.topByMetadata(ctx, rng, "tool", topPanelLimit)
	if err != nil {
		return nil, err
	}
	out.TopTools = tools

	return out, nil
}

// topPanelLimit bounds every "top N" panel. Ten fits the dashboard card without
// scrolling, and the tail of a long-tail distribution is noise anyway.
const topPanelLimit = 10

/*
series buckets events by day.

generate_series LEFT JOINed against the data, not a bare GROUP BY. A day with no
traffic produces no rows, so a plain grouping returns a series with holes — and a
line chart drawn from it connects Monday straight to Wednesday, silently drawing
a slope where there was a gap.
*/
func (r *AnalyticsRepo) series(ctx context.Context, rng domain.AnalyticsRange, aggregate string) ([]domain.TimeSeriesPoint, error) {
	var rows []domain.TimeSeriesPoint

	query := fmt.Sprintf(`
		SELECT
			days.bucket AS bucket,
			COALESCE(stats.value, 0) AS value
		FROM generate_series(
			date_trunc('day', ?::timestamptz),
			date_trunc('day', ?::timestamptz),
			interval '1 day'
		) AS days(bucket)
		LEFT JOIN (
			SELECT date_trunc('day', occurred_at) AS bucket, %s AS value
			FROM analytics_events
			WHERE occurred_at >= ? AND occurred_at < ? AND kind = ?
			GROUP BY 1
		) AS stats ON stats.bucket = days.bucket
		ORDER BY days.bucket ASC
	`, aggregate)

	// The aggregate is interpolated, never a caller's string: both call sites
	// pass a constant from this file. A column name cannot be a bind parameter,
	// so the only safe form is a fixed set of literals chosen here.
	err := r.db.WithContext(ctx).
		Raw(query, rng.From, rng.To, rng.From, rng.To, domain.EventPageView).
		Scan(&rows).Error
	if err != nil {
		return nil, translate(err)
	}
	return rows, nil
}

// topBy returns the most frequent values of one column.
func (r *AnalyticsRepo) topBy(ctx context.Context, rng domain.AnalyticsRange, column, where string, limit int) ([]domain.LabelledCount, error) {
	var rows []domain.LabelledCount

	// column and where are constants from the panel table above — never caller
	// input. A column name cannot be parameterised, so the safety comes from the
	// value being unreachable from a request.
	query := fmt.Sprintf(`
		SELECT %s AS label, count(*) AS count
		FROM analytics_events
		WHERE occurred_at >= ? AND occurred_at < ? AND %s
		GROUP BY 1
		ORDER BY count DESC, label ASC
		LIMIT ?
	`, column, where)

	if err := r.db.WithContext(ctx).
		Raw(query, rng.From, rng.To, limit).
		Scan(&rows).Error; err != nil {
		return nil, translate(err)
	}
	return rows, nil
}

// topByMetadata returns the most frequent values of one JSONB key.
//
// ->> rather than ->: the former extracts text, the latter a jsonb value that
// would group `"regex"` and `regex` as different labels.
func (r *AnalyticsRepo) topByMetadata(ctx context.Context, rng domain.AnalyticsRange, key string, limit int) ([]domain.LabelledCount, error) {
	var rows []domain.LabelledCount

	// The key IS a bind parameter here — unlike a column name, ->> takes its
	// argument as a value, so nothing is interpolated.
	err := r.db.WithContext(ctx).
		Raw(`
			SELECT metadata ->> ? AS label, count(*) AS count
			FROM analytics_events
			WHERE occurred_at >= ? AND occurred_at < ?
			  AND metadata ->> ? IS NOT NULL
			GROUP BY 1
			ORDER BY count DESC, label ASC
			LIMIT ?
		`, key, rng.From, rng.To, key, limit).
		Scan(&rows).Error
	if err != nil {
		return nil, translate(err)
	}
	return rows, nil
}

// DashboardStats returns the headline counter row.
//
// One query with correlated subselects rather than eight round trips. Each
// subselect is an index-only count over a small table, and the whole thing is a
// single statement the dashboard can afford to run on every load.
func (r *AnalyticsRepo) DashboardStats(ctx context.Context, now time.Time) (*domain.DashboardStats, error) {
	var out domain.DashboardStats

	dayStart := now.Truncate(24 * time.Hour)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())

	err := r.db.WithContext(ctx).
		Raw(`
			SELECT
				(SELECT count(*) FROM projects    WHERE deleted_at IS NULL)                      AS projects,
				(SELECT count(*) FROM blog_posts  WHERE deleted_at IS NULL AND status = 'published') AS published_posts,
				(SELECT count(*) FROM blog_posts  WHERE deleted_at IS NULL AND status = 'draft')     AS draft_posts,
				(SELECT count(*) FROM comments    WHERE deleted_at IS NULL AND status = 'pending')   AS pending_comments,
				(SELECT count(*) FROM messages    WHERE deleted_at IS NULL AND status = 'new')       AS unread_messages,
				(SELECT count(*) FROM media       WHERE deleted_at IS NULL)                      AS media_count,
				(SELECT count(*) FROM analytics_events WHERE kind = 'pageview' AND occurred_at >= ?) AS views_today,
				(SELECT count(*) FROM analytics_events WHERE kind = 'pageview' AND occurred_at >= ?) AS views_this_month
		`, dayStart, monthStart).
		Scan(&out).Error
	if err != nil {
		return nil, translate(err)
	}
	return &out, nil
}

// TopPages returns the most-viewed paths.
func (r *AnalyticsRepo) TopPages(ctx context.Context, rng domain.AnalyticsRange, limit int) ([]domain.LabelledCount, error) {
	if limit <= 0 {
		limit = topPanelLimit
	}
	return r.topBy(ctx, rng, "raw_path", "raw_path <> ''", limit)
}

/*
EnsurePartitions creates partitions ahead of time.

An INSERT whose occurred_at falls outside every partition FAILS. The schema has a
DEFAULT partition as a safety net, so a missed run degrades to rows landing in the
wrong place rather than to dropped writes — but rows in the default partition
cannot be dropped by detaching a month, which is the entire reason the table is
partitioned.

Called at boot and monthly. Idempotent: the DDL is IF NOT EXISTS.
*/
func (r *AnalyticsRepo) EnsurePartitions(ctx context.Context, from time.Time, monthsAhead int) error {
	if monthsAhead < 0 {
		monthsAhead = 0
	}
	start := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC)

	for i := 0; i <= monthsAhead; i++ {
		month := start.AddDate(0, i, 0)
		// The migration installs this helper, so the month arithmetic and the
		// quoting live in one place rather than being restated in Go.
		if err := r.db.WithContext(ctx).
			Exec(`SELECT ensure_analytics_partition(?::date)`, month).Error; err != nil {
			return fmt.Errorf("analytics: create partition for %s: %w",
				month.Format("2006-01"), translate(err))
		}
	}
	return nil
}

/*
DropPartitionsBefore removes expired months.

DROP, not DELETE. Dropping a partition is a catalogue update that returns
instantly and reclaims the disk at once; deleting the same rows would rewrite
them as dead tuples, leave the space to VACUUM, and take minutes on a table this
shape. Being able to do exactly this is why the table is partitioned by month.

The DEFAULT partition is never dropped — it is the safety net, and rows land in
it precisely when something else has gone wrong.
*/
func (r *AnalyticsRepo) DropPartitionsBefore(ctx context.Context, before time.Time) error {
	cutoff := time.Date(before.Year(), before.Month(), 1, 0, 0, 0, 0, time.UTC)

	// The migration ships drop_analytics_partitions_before, which walks
	// pg_inherits and drops by name. Restating that here would mean two
	// implementations of the same catalogue query, and the DDL has to be built by
	// string formatting either way — better that it happens once, in the schema,
	// where the identifier pattern that makes it safe is right beside it.
	var dropped int
	if err := r.db.WithContext(ctx).
		Raw(`SELECT drop_analytics_partitions_before(?::date)`, cutoff).
		Scan(&dropped).Error; err != nil {
		return fmt.Errorf("analytics: drop partitions before %s: %w",
			cutoff.Format("2006-01"), translate(err))
	}
	return nil
}
