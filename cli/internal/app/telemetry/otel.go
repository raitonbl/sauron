package telemetry

import (
	"context"
	"net/http"
	"os"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc/filters"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/stats"

	"github.com/delfimarime/hecate/plugin-sdk/protocol"
)

// ExporterEnv is the variable that turns traces on by naming an exporter: otlp (over the
// protocol OTEL_EXPORTER_OTLP_[TRACES_]PROTOCOL names, grpc or http/protobuf) or console
// (on stderr). The OTLP exporters read their own OTEL_EXPORTER_OTLP_* settings.
const ExporterEnv = "OTEL_TRACES_EXPORTER"

// operations leaves out go-plugin's own services (controller, broker, stdio): they are
// plumbing, and the controller's Shutdown arrives after the trace relay is closed.
var operations = filters.Not(filters.ServicePrefix("plugin."))

// Enabled tells whether the environment turns traces on.
func Enabled() bool {
	v := os.Getenv(ExporterEnv)
	return v != "" && v != "none"
}

// NewProvider returns the tracer provider of the service name at version, with no span
// processor yet: register NewProcessor's. Its Shutdown must run before the process
// exits; a CLI otherwise loses its last spans.
func NewProvider(name, version string) *sdktrace.TracerProvider {
	return sdktrace.NewTracerProvider(sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL,
		semconv.ServiceName(name), semconv.ServiceVersion(version))))
}

// NewProcessor batches spans to the exporter the environment names; a relay can feed it.
func NewProcessor(ctx context.Context) (sdktrace.SpanProcessor, error) {
	exporter, err := newExporter(ctx)
	if err != nil {
		return nil, err
	}
	return sdktrace.NewBatchSpanProcessor(exporter), nil
}

// HTTPTransport records a span of tp per request next carries, and sends the trace
// context along.
func HTTPTransport(next http.RoundTripper, tp trace.TracerProvider) http.RoundTripper {
	return otelhttp.NewTransport(next, otelhttp.WithTracerProvider(tp), otelhttp.WithPropagators(protocol.Propagator()))
}

// GRPCClientHandler records a span of tp per call Hecate makes to a plugin, sending the
// trace context along.
func GRPCClientHandler(tp trace.TracerProvider) stats.Handler {
	return otelgrpc.NewClientHandler(otelgrpc.WithFilter(operations),
		otelgrpc.WithTracerProvider(tp), otelgrpc.WithPropagators(protocol.Propagator()))
}
