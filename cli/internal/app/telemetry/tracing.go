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

// With traces off, provider is a no-op and relay stays nil; only a recording one holds the rest.
type tracing struct {
	provider trace.TracerProvider
	off      bool
	relay    Relay
	sdk      *sdktrace.TracerProvider
	mask     *config.SecretMask
	stderr   zapcore.WriteSyncer
	router   *TraceFileRouter
}

func newNoopTracing() *tracing {
	return &tracing{provider: noop.NewTracerProvider(), off: true}
}

type recordingTracingParams struct {
	fx.In
	Build  config.BuildInfo
	Mask   *config.SecretMask
	Stderr zapcore.WriteSyncer `name:"stderr"`
	Router *TraceFileRouter
}

// Each span goes, as it ends, to its trace's file and, when OTEL_TRACES_EXPORTER is console, in
// batches to stderr, masked as the mask is at export. The exporters are created on start, so spans
// ended before are dropped; stop flushes them, then closes the router's files. Never installed as
// OpenTelemetry's global.
func newRecordingTracing(in recordingTracingParams) *tracing {
	provider := newSDKTracerProvider(in.Build.Name, in.Build.Version)
	return &tracing{provider: provider, sdk: provider, mask: in.Mask, stderr: in.Stderr, router: in.Router}
}

func (t *tracing) start(ctx context.Context) error {
	// The file client has nothing to start.
	files := otlptrace.NewUnstarted(newSecretMaskingTraceClient(newSpanFileClient(t.router), t.mask))
	processors := broadcastingSpanProcessor{sdktrace.NewSimpleSpanProcessor(files)}
	if consoleExporterEnabled() {
		console, err := newConsoleSpanProcessor(ctx, t.mask, t.stderr)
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

func (t *tracing) stop(ctx context.Context) error {
	return errors.Join(t.sdk.Shutdown(ctx), t.router.closeAll())
}

func newTracerProvider(t *tracing) trace.TracerProvider {
	return t.provider
}

// The graph's one trace.Tracer; only what instruments a transport takes the provider instead.
func newTracer(tp trace.TracerProvider, build config.BuildInfo) trace.Tracer {
	return tp.Tracer(build.Name)
}

// Nil with traces off. The plugins reach the tracing through it, so they start after it and find
// its relay set.
func newRelay(t *tracing) Relay {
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

func LoggerWithTrace(ctx context.Context, logger *zap.Logger) *zap.Logger {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return logger
	}
	return logger.With(zap.String("trace.id", sc.TraceID().String()), zap.String("span.id", sc.SpanID().String()))
}

// Samples every span, whatever OTEL_TRACES_SAMPLER says, since the report's traces.jsonl holds them all.
// Its Shutdown must run before the process exits, or the last spans are lost.
func newSDKTracerProvider(name, version string) *sdktrace.TracerProvider {
	return sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()),
		sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(name), semconv.ServiceVersion(version))))
}
