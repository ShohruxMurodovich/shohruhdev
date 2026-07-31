package obs

import (
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// Metrics is the application's Prometheus collector set.
//
// The cardinality discipline here is the whole point. Prometheus stores one time
// series per unique label combination, and memory grows with that count — so an
// unbounded label will take down the TSDB long before request volume does. The
// rules applied below:
//
//   - route is the registered PATTERN (`/api/v1/projects/:slug`), never the
//     concrete path. Using the concrete path makes every blog slug its own series.
//   - high-volume counters use status_class (2xx/4xx/5xx), not exact codes.
//   - nothing is ever labelled with a user ID, IP, slug, or query string.
type Metrics struct {
	Registry *prometheus.Registry

	HTTPRequests     *prometheus.CounterVec
	HTTPDuration     *prometheus.HistogramVec
	HTTPInFlight     prometheus.Gauge
	HTTPResponseSize *prometheus.HistogramVec

	DBQueries     *prometheus.CounterVec
	DBDuration    *prometheus.HistogramVec
	DBConnsOpen   prometheus.Gauge
	DBConnsIdle   prometheus.Gauge
	DBConnsWaited prometheus.Counter

	CacheOps prometheus.CounterVec

	// GitHubRateLimit tracks the remaining GraphQL point budget. GraphQL bills
	// by query cost rather than request count, and the contribution calendar is
	// an expensive query — so request-count monitoring would miss an impending
	// exhaustion entirely.
	GitHubRateLimit prometheus.Gauge
	GitHubRequests  *prometheus.CounterVec

	AuthAttempts *prometheus.CounterVec
	// TokenReuseDetected is a security signal, not a performance one. Any
	// non-zero rate warrants investigation, so it gets its own counter rather
	// than hiding as a label on a generic auth metric.
	TokenReuseDetected prometheus.Counter

	EmailsSent *prometheus.CounterVec
}

// NewMetrics registers every collector against a fresh registry.
//
// A dedicated registry rather than the default global one: the default registry
// is process-wide mutable state that any imported library can write to, which
// makes tests order-dependent and duplicate registrations panic.
func NewMetrics(namespace string) *Metrics {
	reg := prometheus.NewRegistry()

	m := &Metrics{
		Registry: reg,

		HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace,
			Name:      "http_requests_total",
			Help:      "Total HTTP requests by method, route pattern and status class.",
		}, []string{"method", "route", "status_class"}),

		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace,
			Name:      "http_request_duration_seconds",
			Help:      "HTTP request latency by method and route pattern.",
			// Buckets tuned for an API that should answer in tens of
			// milliseconds. The default client_golang buckets top out at 10s,
			// which wastes resolution where it matters and provides none at the
			// 5–50ms range where this service actually lives.
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5},
		}, []string{"method", "route"}),

		HTTPInFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: namespace,
			Name:      "http_requests_in_flight",
			Help:      "Requests currently being served.",
		}),

		HTTPResponseSize: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace,
			Name:      "http_response_size_bytes",
			Help:      "Response body size by route pattern.",
			Buckets:   prometheus.ExponentialBuckets(256, 4, 8),
		}, []string{"route"}),

		DBQueries: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace,
			Name:      "db_queries_total",
			Help:      "Database queries by operation and outcome.",
		}, []string{"operation", "outcome"}),

		DBDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace,
			Name:      "db_query_duration_seconds",
			Help:      "Database query latency by operation.",
			Buckets:   []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.5, 1},
		}, []string{"operation"}),

		DBConnsOpen: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: namespace,
			Name:      "db_connections_open",
			Help:      "Open database connections.",
		}),

		DBConnsIdle: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: namespace,
			Name:      "db_connections_idle",
			Help:      "Idle database connections.",
		}),

		DBConnsWaited: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: namespace,
			Name:      "db_connections_waited_total",
			Help:      "Times a caller waited for a free connection. Sustained growth means the pool is undersized.",
		}),

		CacheOps: *prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace,
			Name:      "cache_operations_total",
			Help:      "Cache operations by operation and result (hit/miss/error).",
		}, []string{"operation", "result"}),

		GitHubRateLimit: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: namespace,
			Name:      "github_rate_limit_remaining",
			Help:      "Remaining GitHub GraphQL points. GraphQL bills by cost, not request count.",
		}),

		GitHubRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace,
			Name:      "github_requests_total",
			Help:      "GitHub API calls by endpoint and outcome.",
		}, []string{"endpoint", "outcome"}),

		AuthAttempts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace,
			Name:      "auth_attempts_total",
			Help:      "Authentication attempts by method and outcome.",
		}, []string{"method", "outcome"}),

		TokenReuseDetected: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: namespace,
			Name:      "auth_token_reuse_detected_total",
			Help:      "Refresh tokens presented after consumption. Non-zero means a token leaked.",
		}),

		EmailsSent: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: namespace,
			Name:      "emails_sent_total",
			Help:      "Outbound emails by kind and outcome.",
		}, []string{"kind", "outcome"}),
	}

	reg.MustRegister(
		// Process and Go runtime metrics: heap, goroutines, GC, file
		// descriptors. Free, and the first thing you want when the service
		// starts misbehaving for reasons unrelated to request handling.
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		collectors.NewGoCollector(),

		m.HTTPRequests, m.HTTPDuration, m.HTTPInFlight, m.HTTPResponseSize,
		m.DBQueries, m.DBDuration, m.DBConnsOpen, m.DBConnsIdle, m.DBConnsWaited,
		&m.CacheOps,
		m.GitHubRateLimit, m.GitHubRequests,
		m.AuthAttempts, m.TokenReuseDetected,
		m.EmailsSent,
	)

	return m
}

// StatusClass buckets a status code into 2xx/4xx/5xx.
//
// Bucketing rather than recording the exact code cuts the series count on the
// hottest metric by roughly an order of magnitude, and in practice nobody alerts
// on "rate of 418" — they alert on the rate of failures.
func StatusClass(status int) string {
	switch {
	case status < 200:
		return "1xx"
	case status < 300:
		return "2xx"
	case status < 400:
		return "3xx"
	case status < 500:
		return "4xx"
	default:
		return "5xx"
	}
}

// StatusString renders a status code for the rare metric that needs the exact
// value. Avoids a strconv import at every call site.
func StatusString(status int) string { return strconv.Itoa(status) }

// Outcome renders an error as a success/error label value.
func Outcome(err error) string {
	if err != nil {
		return "error"
	}
	return "success"
}
