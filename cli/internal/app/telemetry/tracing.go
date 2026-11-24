package telemetry

import (
	"context"
	"errors"
	"fmt"

	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

var errNotStarted = errors.New("telemetry: tracing has not started")

// tracer: with traces off the provider is a no-op and there is no relay.
type tracer struct {
	provider trace.TracerProvider
	off      bool
	relay    Relay
}

// newTracer builds the provider from the OTEL_* environment. Its exporter is created
// when the application starts, with the start's ctx, and flushed when it stops; spans
// ended before are dropped. It is never installed as OpenTelemetry's global.
func newTracer(lc fx.Lifecycle, build config.BuildInfo) *tracer {
	if !enabled() {
		return &tracer{provider: noop.NewTracerProvider(), off: true}
	}
	provider := newProvider(build.Name, build.Version)
	t := &tracer{provider: provider}
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			processor, err := newProcessor(ctx)
			if err != nil {
				return fmt.Errorf("telemetry: %w", err)
			}
			provider.RegisterSpanProcessor(processor)
			t.relay = relayInto(processor)
			return nil
		},
		OnStop: provider.Shutdown,
	})
	return t
}

func newTracerProvider(t *tracer) trace.TracerProvider {
	return t.provider
}

// newSpanTracer is the graph's one trace.Tracer, named after the build: whatever records
// spans takes it, and only what instruments a transport takes the provider.
func newSpanTracer(tp trace.TracerProvider, build config.BuildInfo) trace.Tracer {
	return tp.Tracer(build.Name)
}

// newRelay sends the plugins' spans on with Sauron's own; nil with traces off. Plugins
// start after the tracer, which they depend on through it, so it has its relay.
func newRelay(t *tracer) Relay {
	if t.off {
		return nil
	}
	return func(ctx context.Context, spans []*tracepb.ResourceSpans) error {
		if t.relay == nil {
			return errNotStarted
		}
		return t.relay(ctx, spans)
	}
}

func WithTrace(ctx context.Context, logger *zap.Logger) *zap.Logger {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return logger
	}
	return logger.With(zap.String("trace.id", sc.TraceID().String()), zap.String("span.id", sc.SpanID().String()))
}
