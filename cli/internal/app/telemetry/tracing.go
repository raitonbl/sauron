package telemetry

import (
	"context"
	"errors"
	"fmt"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

var errNotStarted = errors.New("telemetry: tracing has not started")

// tracer: with traces off the provider is a no-op and there is no relay. A recording tracer
// also holds what its start and stop need.
type tracer struct {
	provider trace.TracerProvider
	off      bool
	relay    Relay
	sdk      *sdktrace.TracerProvider
	mask     *config.SecretMask
	stderr   zapcore.WriteSyncer
	router   *TraceFileRouter
}

// newTracer is the tracer of a command that records no span.
func newTracer() *tracer {
	return &tracer{provider: noop.NewTracerProvider(), off: true}
}

type recordingTracerParams struct {
	fx.In
	Build  config.BuildInfo
	Mask   *config.SecretMask
	Stderr zapcore.WriteSyncer `name:"stderr"`
	Router *TraceFileRouter
}

// newRecordingTracer sends a span, as it ends, to its trace's file through router, and in
// batches to the console exporter, which writes to stderr, when OTEL_TRACES_EXPORTER is
// console. Both see the spans masked with mask as it is when each span is exported. The
// exporters are created when the application starts, with the start's ctx; spans ended before
// are dropped. It stops by flushing them, then closing router's files. It is never installed as
// OpenTelemetry's global.
func newRecordingTracer(in recordingTracerParams) *tracer {
	provider := newProvider(in.Build.Name, in.Build.Version)
	return &tracer{provider: provider, sdk: provider, mask: in.Mask, stderr: in.Stderr, router: in.Router}
}

func (t *tracer) start(ctx context.Context) error {
	// The file client has nothing to start.
	files := otlptrace.NewUnstarted(newSecretMaskingTraceClient(newSpanFileClient(t.router), t.mask))
	processors := broadcastingSpanProcessor{sdktrace.NewSimpleSpanProcessor(files)}
	if enabled() {
		console, err := newProcessor(ctx, t.mask, t.stderr)
		if err != nil {
			return fmt.Errorf("telemetry: %w", err)
		}
		processors = append(processors, console)
	}
	for _, p := range processors {
		t.sdk.RegisterSpanProcessor(p)
	}
	t.relay = relayInto(processors)
	return nil
}

func (t *tracer) stop(ctx context.Context) error {
	return errors.Join(t.sdk.Shutdown(ctx), t.router.close())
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

// newProvider's Shutdown must run before the process exits; a CLI otherwise loses its last spans.
// It samples every span, whatever OTEL_TRACES_SAMPLER says, since the report's traces.jsonl
// holds them all.
func newProvider(name, version string) *sdktrace.TracerProvider {
	return sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(name), semconv.ServiceVersion(version))))
}
