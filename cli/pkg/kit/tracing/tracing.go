// Package tracing sets up OpenTelemetry traces the same way for Hecate and for its
// plugins, from the standard OTEL_* environment, and instruments what calls other
// systems: HTTP clients here, gRPC in the plugin glue.
//
// Traces are off unless OTEL_TRACES_EXPORTER names an exporter: otlp (over the protocol
// OTEL_EXPORTER_OTLP_[TRACES_]PROTOCOL names, grpc or http/protobuf) or console (on
// stderr). The OTLP exporters read their own OTEL_EXPORTER_OTLP_* settings. Off, the global tracer
// provider stays OpenTelemetry's no-op one and nothing is recorded.
package tracing

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
)

// ExporterEnv is the variable that turns traces on by naming an exporter.
const ExporterEnv = "OTEL_TRACES_EXPORTER"

// Shutdown flushes the spans not exported yet and stops the provider.
type Shutdown func(context.Context) error

// Enabled tells whether the environment turns traces on.
func Enabled() bool {
	v := os.Getenv(ExporterEnv)
	return v != "" && v != "none"
}

// Setup installs, as OpenTelemetry's globals, the tracer provider of the service name
// at version and the W3C trace-context propagator, so spans and their context reach
// the systems called over HTTP and gRPC. With traces off it installs only the
// propagator. The returned Shutdown must run before the process exits; a CLI otherwise
// loses its last spans.
func Setup(ctx context.Context, name, version string) (Shutdown, error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	if !Enabled() {
		return func(context.Context) error { return nil }, nil
	}
	exporter, err := newExporter(ctx)
	if err != nil {
		return nil, err
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL,
			semconv.ServiceName(name), semconv.ServiceVersion(version))),
	)
	otel.SetTracerProvider(provider)
	return func(ctx context.Context) error {
		if err := provider.Shutdown(ctx); err != nil {
			return fmt.Errorf("tracing: shutdown: %w", err)
		}
		return nil
	}, nil
}

// Environ is the part of the environment that configures OpenTelemetry (every OTEL_*
// variable), to hand to a child process that gets nothing else, such as a plugin.
func Environ() []string {
	var out []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "OTEL_") {
			out = append(out, kv)
		}
	}
	return out
}

// HTTPClient returns base, or http.DefaultClient's settings when nil, with a transport
// that records a span per request and sends the trace context along.
func HTTPClient(base *http.Client) *http.Client {
	c := &http.Client{}
	if base != nil {
		*c = *base //nolint:govet // copies the settings, not a lock: http.Client has none
	}
	transport := c.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	c.Transport = otelhttp.NewTransport(transport)
	return c
}
