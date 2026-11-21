// Package tracing sets up OpenTelemetry traces: Hecate's provider from the standard
// OTEL_* environment (NewProvider), a plugin's relayed through Hecate (Relayed), and
// instruments what calls other systems over HTTP and gRPC.
//
// Hecate's provider is injected, never global. A plugin process has no graph, so its
// side (Relayed, HTTPClient, GRPCServerHandler) uses OpenTelemetry's globals.
//
// Hecate's traces are off unless OTEL_TRACES_EXPORTER names an exporter: otlp (over the
// protocol OTEL_EXPORTER_OTLP_[TRACES_]PROTOCOL names, grpc or http/protobuf) or console
// (on stderr). The OTLP exporters read their own OTEL_EXPORTER_OTLP_* settings.
package tracing

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
)

// ExporterEnv is the variable that turns traces on by naming an exporter.
const ExporterEnv = "OTEL_TRACES_EXPORTER"

// relayTimeout bounds one export of a plugin's span to Hecate's local relay.
const relayTimeout = time.Second

// Shutdown flushes the spans not exported yet and stops the provider.
type Shutdown func(context.Context) error

// Enabled tells whether the environment turns traces on.
func Enabled() bool {
	v := os.Getenv(ExporterEnv)
	return v != "" && v != "none"
}

// Propagator is the W3C trace-context and baggage propagator.
func Propagator() propagation.TextMapPropagator {
	return propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{})
}

// Propagate installs Propagator as OpenTelemetry's global, for a plugin process.
func Propagate() {
	otel.SetTextMapPropagator(Propagator())
}

// NewProvider returns the tracer provider of the service name at version, with no span
// processor yet: register NewProcessor's. Its Shutdown must run before the process
// exits; a CLI otherwise loses its last spans.
func NewProvider(name, version string) *sdktrace.TracerProvider {
	return sdktrace.NewTracerProvider(serviceResource(name, version))
}

// NewProcessor batches spans to the exporter the environment names; a Relay can feed it.
func NewProcessor(ctx context.Context) (sdktrace.SpanProcessor, error) {
	exporter, err := newExporter(ctx)
	if err != nil {
		return nil, err
	}
	return sdktrace.NewBatchSpanProcessor(exporter), nil
}

// Relayed installs, for a plugin, the propagator and a tracer provider that exports to
// conn, where Hecate serves the OTLP TraceService.
func Relayed(ctx context.Context, conn *grpc.ClientConn, name string) (Shutdown, error) {
	Propagate()
	// No retries and a short timeout: the relay is local, and once go-plugin closed it a
	// retrying export would hold every span's End.
	exporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithGRPCConn(conn),
		otlptracegrpc.WithRetry(otlptracegrpc.RetryConfig{Enabled: false}),
		otlptracegrpc.WithTimeout(relayTimeout))
	if err != nil {
		return nil, fmt.Errorf("tracing: relay exporter: %w", err)
	}
	// Each span is exported as it ends, not batched: go-plugin closes conn before the
	// plugin exits, so a batch flushed at exit would be lost.
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter), serviceResource(name, ""))
	otel.SetTracerProvider(provider)
	return shutdownOf(provider), nil
}

func serviceResource(name, version string) sdktrace.TracerProviderOption {
	return sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL,
		semconv.ServiceName(name), semconv.ServiceVersion(version)))
}

func shutdownOf(provider *sdktrace.TracerProvider) Shutdown {
	return func(ctx context.Context) error {
		if err := provider.Shutdown(ctx); err != nil {
			return fmt.Errorf("tracing: shutdown: %w", err)
		}
		return nil
	}
}

// HTTPTransport records a span of tp per request next carries, and sends the trace
// context along.
func HTTPTransport(next http.RoundTripper, tp trace.TracerProvider) http.RoundTripper {
	return otelhttp.NewTransport(next, otelhttp.WithTracerProvider(tp), otelhttp.WithPropagators(Propagator()))
}

// HTTPClient returns base, or http.DefaultClient's settings when nil, with a transport
// that records a span of the global provider per request: for plugins.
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
