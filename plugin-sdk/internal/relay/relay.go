// Package relay is the plugin side of OpenTelemetry traces: Relayed exports a plugin's
// spans to Sauron, and ServerHandler instruments what the plugin serves.
//
// A plugin process has no graph, so this side uses OpenTelemetry's globals.
package relay

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"google.golang.org/grpc"

	"github.com/delfimarime/sauron/plugin-sdk/protocol"
)

// relayTimeout bounds one export of a plugin's span to Sauron's local relay.
const relayTimeout = time.Second

// Shutdown flushes the spans not exported yet and stops the provider.
type Shutdown func(context.Context) error

// Propagate installs Propagator as OpenTelemetry's global, for a plugin process.
func Propagate() {
	otel.SetTextMapPropagator(protocol.Propagator())
}

// Relayed installs, for a plugin, the propagator and a tracer provider that exports to
// conn, where Sauron serves the OTLP TraceService.
func Relayed(ctx context.Context, conn *grpc.ClientConn, name string) (Shutdown, error) {
	Propagate()
	// No retries and a short timeout: the relay is local, and once go-plugin closed it a
	// retrying export would hold every span's End.
	exporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithGRPCConn(conn),
		otlptracegrpc.WithRetry(otlptracegrpc.RetryConfig{Enabled: false}),
		otlptracegrpc.WithTimeout(relayTimeout))
	if err != nil {
		return nil, fmt.Errorf("relay: relay exporter: %w", err)
	}
	// Each span is exported as it ends, not batched: go-plugin closes conn before the
	// plugin exits, so a batch flushed at exit would be lost.
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter),
		sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(name), semconv.ServiceVersion(""))))
	otel.SetTracerProvider(provider)
	return func(ctx context.Context) error {
		if err := provider.Shutdown(ctx); err != nil {
			return fmt.Errorf("relay: shutdown: %w", err)
		}
		return nil
	}, nil
}
