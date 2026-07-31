// Package obs holds cross-cutting observability: structured logging, tracing and
// metrics. It is the one package permitted to import from everywhere, because
// every layer needs to be observable.
package obs

import (
	"context"
	"log/slog"
	"os"
	"strings"

	"go.opentelemetry.io/otel/trace"
)

// contextKey is unexported so nothing outside this package can collide with our
// context keys.
type contextKey struct{ name string }

var (
	loggerKey    = contextKey{"logger"}
	requestIDKey = contextKey{"request_id"}
)

// NewLogger builds the application logger.
//
// JSON in production because Loki has to parse it; text in development because a
// human has to read it. Source location is attached at debug level only — it costs
// a runtime.Caller per line, which is not worth paying for info-level logs in
// production.
func NewLogger(level, format string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{
		Level:     lvl,
		AddSource: lvl == slog.LevelDebug,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			// Redact anything that looks like a credential, wherever it appears.
			// A belt-and-braces measure: no code should log these, but one
			// slog.Any("config", cfg) is all it takes, and a leaked secret in a
			// log aggregator is very hard to walk back.
			switch strings.ToLower(a.Key) {
			case "password", "secret", "token", "authorization",
				"access_token", "refresh_token", "api_key", "apikey",
				"jwt_access_secret", "jwt_refresh_secret", "cookie":
				return slog.String(a.Key, "***")
			}
			return a
		},
	}

	var h slog.Handler
	if strings.ToLower(format) == "text" {
		h = slog.NewTextHandler(os.Stdout, opts)
	} else {
		h = slog.NewJSONHandler(os.Stdout, opts)
	}
	return slog.New(h)
}

// WithLogger stores a logger on the context.
func WithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey, l)
}

// L retrieves the context's logger, falling back to the default.
//
// Never returns nil. A logging call is not worth a panic, and a nil check at
// every call site would be noise.
func L(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(loggerKey).(*slog.Logger); ok && l != nil {
		return l
	}
	return slog.Default()
}

// WithRequestID stores a request ID on the context.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

// RequestID retrieves the request ID, or "" when unset.
func RequestID(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey).(string); ok {
		return id
	}
	return ""
}

// LoggerFor returns a logger tagged with the request ID and the active trace and
// span IDs.
//
// The trace ID is what makes logs and traces navigable together: given a slow
// request in Grafana you can pivot straight to its log lines, and from a log line
// to the trace. Without it you have two disconnected haystacks.
func LoggerFor(ctx context.Context, base *slog.Logger) *slog.Logger {
	l := base
	if id := RequestID(ctx); id != "" {
		l = l.With(slog.String("request_id", id))
	}
	if sc := trace.SpanContextFromContext(ctx); sc.IsValid() {
		l = l.With(
			slog.String("trace_id", sc.TraceID().String()),
			slog.String("span_id", sc.SpanID().String()),
		)
	}
	return l
}
