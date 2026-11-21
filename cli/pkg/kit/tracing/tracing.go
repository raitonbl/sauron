// Package tracing sets up OpenTelemetry traces: Hecate's from the standard OTEL_*
// environment (Setup), a plugin's relayed through Hecate (Relayed), and instruments
// what calls other systems: HTTP clients here, gRPC in the plugin glue.
//
// Hecate's traces are off unless OTEL_TRACES_EXPORTER names an exporter: otlp (over the
// protocol OTEL_EXPORTER_OTLP_[TRACES_]PROTOCOL names, grpc or http/protobuf) or console
// (on stderr). The OTLP exporters read their own OTEL_EXPORTER_OTLP_* settings. Off, the
// global tracer provider stays OpenTelemetry's no-op one and nothing is recorded.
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

// Propagate installs the W3C trace-context propagator as OpenTelemetry's global, so a
// span's context reaches the systems called over HTTP and gRPC, and continues from the
// calls received.
func Propagate() {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
}

// Setup installs, as OpenTelemetry's globals, the propagator and the tracer provider
// of the service name at version. Its Relay sends on the spans plugins record, batched
// and exported with Hecate's own; with traces off there is no provider and the Relay
// is nil. The returned Shutdown must run before the process exits; a CLI otherwise
// loses its last spans.
func Setup(ctx context.Context, name, version string) (Shutdown, Relay, error) {
	Propagate()
	if !Enabled() {
		return func(context.Context) error { return nil }, nil, nil
	}
	exporter, err := newExporter(ctx)
	if err != nil {
		return nil, nil, err
	}
	batch := sdktrace.NewBatchSpanProcessor(exporter)
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(batch), serviceResource(name, version))
	otel.SetTracerProvider(provider)
	return shutdownOf(provider), newRelay(batch), nil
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
