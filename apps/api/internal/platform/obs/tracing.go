package obs

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// TracingOptions configures the tracer provider.
type TracingOptions struct {
	ServiceName    string
	ServiceVersion string
	Environment    string
	Endpoint       string
	SampleRatio    float64
}

// InitTracing sets up the global tracer provider and returns its shutdown func.
//
// The returned shutdown must be called before the process exits, or spans buffered
// in the batch processor are lost — which reliably means the trace for the request
// that crashed the service is the one you don't get.
func InitTracing(ctx context.Context, opts TracingOptions) (func(context.Context) error, error) {
	// Insecure gRPC: the collector runs on the same host over the compose
	// network, never across the public internet. TLS between two containers on a
	// private bridge buys nothing and adds a certificate to rotate.
	exporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint(opts.Endpoint),
		otlptracegrpc.WithInsecure(),
		otlptracegrpc.WithTimeout(5*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("create otlp exporter (%s): %w", opts.Endpoint, err)
	}

	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName(opts.ServiceName),
			semconv.ServiceVersion(opts.ServiceVersion),
			attribute.String("deployment.environment", opts.Environment),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("build otel resource: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter,
			sdktrace.WithBatchTimeout(5*time.Second),
			sdktrace.WithMaxExportBatchSize(512),
		),
		sdktrace.WithResource(res),
		// ParentBased so a sampling decision made upstream is respected: if the
		// web app sampled a request, the API must sample the same request or the
		// trace has a hole in the middle.
		sdktrace.WithSampler(
			sdktrace.ParentBased(sdktrace.TraceIDRatioBased(opts.SampleRatio)),
		),
	)

	otel.SetTracerProvider(tp)

	// W3C tracecontext plus baggage. Without a propagator registered, spans are
	// created but never linked across services — you get many single-span traces
	// instead of one useful one.
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return func(ctx context.Context) error {
		// Bound the flush. An unreachable collector at shutdown must not hold a
		// deploy open indefinitely.
		flushCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return tp.Shutdown(flushCtx)
	}, nil
}
