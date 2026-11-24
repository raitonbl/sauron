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

	"github.com/delfimarime/sauron/plugin-sdk/protocol"
)

const exporterEnv = "OTEL_TRACES_EXPORTER"

// operations leaves out go-plugin's own services (controller, broker, stdio): they are
// plumbing, and the controller's Shutdown arrives after the trace relay is closed.
var operations = filters.Not(filters.ServicePrefix("plugin."))

func enabled() bool {
	v := os.Getenv(exporterEnv)
	return v != "" && v != "none"
}

// newProvider's Shutdown must run before the process exits; a CLI otherwise loses its last spans.
func newProvider(name, version string) *sdktrace.TracerProvider {
	return sdktrace.NewTracerProvider(sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL,
		semconv.ServiceName(name), semconv.ServiceVersion(version))))
}

func newProcessor(ctx context.Context) (sdktrace.SpanProcessor, error) {
	exporter, err := newExporter(ctx)
	if err != nil {
		return nil, err
	}
	return sdktrace.NewBatchSpanProcessor(exporter), nil
}

func httpTransport(next http.RoundTripper, tp trace.TracerProvider) http.RoundTripper {
	return otelhttp.NewTransport(next, otelhttp.WithTracerProvider(tp), otelhttp.WithPropagators(protocol.Propagator()))
}

func GRPCClientHandler(tp trace.TracerProvider) stats.Handler {
	return otelgrpc.NewClientHandler(otelgrpc.WithFilter(operations),
		otelgrpc.WithTracerProvider(tp), otelgrpc.WithPropagators(protocol.Propagator()))
}
