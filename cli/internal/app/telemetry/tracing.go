package telemetry

import (
	"context"
	"errors"
	"fmt"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

// errNotStarted is the Relay's answer before the tracer started.
var errNotStarted = errors.New("telemetry: tracing has not started")

// Tracer is Hecate's OpenTelemetry tracer provider, with the span processor its spans
// are batched by once started. With traces off the provider is a no-op.
type Tracer struct {
	trace.TracerProvider
	processor sdktrace.SpanProcessor
}

// newTracer builds the provider from the OTEL_* environment. Its exporter is created
// when the application starts, with the start's ctx, and flushed when it stops; spans
// ended before are dropped. It is never installed as OpenTelemetry's global.
func newTracer(lc fx.Lifecycle, build config.BuildInfo) *Tracer {
	if !tracing.Enabled() {
		return &Tracer{TracerProvider: noop.NewTracerProvider()}
	}
	provider := tracing.NewProvider(build.Name, build.Version)
	t := &Tracer{TracerProvider: provider}
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			processor, err := tracing.NewProcessor(ctx)
			if err != nil {
				return fmt.Errorf("telemetry: %w", err)
			}
			provider.RegisterSpanProcessor(processor)
			t.processor = processor
			return nil
		},
		OnStop: provider.Shutdown,
	})
	return t
}

func newTracerProvider(t *Tracer) trace.TracerProvider {
	return t.TracerProvider
}

// newRelay sends the plugins' spans on with Hecate's own; nil with traces off. Plugins
// start after the tracer, which they depend on through it, so it has its processor.
func newRelay(t *Tracer) tracing.Relay {
	if _, off := t.TracerProvider.(noop.TracerProvider); off {
		return nil
	}
	return func(ctx context.Context, spans []*tracepb.ResourceSpans) error {
		if t.processor == nil {
			return errNotStarted
		}
		return tracing.NewRelay(t.processor)(ctx, spans)
	}
}

// WithTrace returns logger with the ECS trace.id and span.id of the span in ctx, so a
// log line links to its trace; logger itself when ctx carries no span.
func WithTrace(ctx context.Context, logger *zap.Logger) *zap.Logger {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return logger
	}
	return logger.With(zap.String("trace.id", sc.TraceID().String()), zap.String("span.id", sc.SpanID().String()))
}
