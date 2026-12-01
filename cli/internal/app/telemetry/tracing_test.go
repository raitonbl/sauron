package telemetry

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestNewTracing(t *testing.T) {
	tests := []struct {
		name       string
		exporter   string
		newTracing func(lc fx.Lifecycle) *tracing
		wantSDK    bool
	}{
		{name: "off, a no-op provider whatever the environment", exporter: "console", newTracing: func(fx.Lifecycle) *tracing { return newNoopTracing() }},
		{name: "recording, processed once started", wantSDK: true, newTracing: newRecordingTracingOf},
		{name: "recording, an unknown exporter is ignored", exporter: "carrier-pigeon", wantSDK: true, newTracing: newRecordingTracingOf},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(tracesExporterEnv, tt.exporter)
			global := otel.GetTracerProvider()
			lc := fxtest.NewLifecycle(t)

			// Act
			got := tt.newTracing(lc)
			err := lc.Start(t.Context())

			// Assert
			_, isSDK := got.provider.(*sdktrace.TracerProvider)
			assert.Equal(t, tt.wantSDK, isSDK)
			assert.Equal(t, got.provider, newTracerProvider(got))
			assert.Same(t, global, otel.GetTracerProvider(), "never the global")
			require.NoError(t, err)
			assert.Equal(t, tt.wantSDK, got.relay != nil)
			require.NoError(t, lc.Stop(t.Context()))
		})
	}
}

func TestNewTracer(t *testing.T) {
	// Arrange
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() { _ = provider.Shutdown(context.WithoutCancel(t.Context())) })

	// Act
	_, span := newTracer(provider, build).Start(t.Context(), "push")
	span.End()

	// Assert
	ended := recorder.Ended()
	require.Len(t, ended, 1)
	assert.Equal(t, build.Name, ended[0].InstrumentationScope().Name)
}

func newRecordingTracingOf(lc fx.Lifecycle) *tracing {
	t := newRecordingTracing(recordingTracingParams{Build: build, Mask: new(config.SecretMask), Stderr: zapcore.AddSync(io.Discard), Router: newTraceFileRouter()})
	lc.Append(fx.Hook{OnStart: t.start, OnStop: t.stop})
	return t
}

// The secret is added to the mask once the tracing has started, as the plugin registry does.
func TestNewRecordingTracingMasksFiles(t *testing.T) {
	// Arrange
	root := t.TempDir()
	router := newTraceFileRouter()
	mask := new(config.SecretMask)
	recording := newRecordingTracing(recordingTracingParams{Build: build, Mask: mask, Stderr: zapcore.AddSync(io.Discard), Router: router})
	require.NoError(t, recording.start(t.Context()))
	require.NoError(t, router.Open("", root))
	mask.Add(knownSecret)

	// Act
	_, span := newTracer(recording.provider, build).Start(t.Context(), "push", trace.WithAttributes(attribute.String("detail", "token="+knownSecret)))
	span.End()

	// Assert
	require.NoError(t, recording.stop(t.Context()))
	spans := spansIn(t, filepath.Join(root, "traces.jsonl"))
	require.Len(t, spans, 1)
	assert.Equal(t, map[string]any{"detail": "token=***"}, attributesOf(spans[0].GetAttributes()))
}

func TestNewRelay(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tests := []struct {
		name      string
		tracing   *tracing
		wantRelay bool
		wantErr   error
	}{
		{name: "traces off, no relay", tracing: &tracing{provider: noop.NewTracerProvider(), off: true}},
		{name: "before the start", tracing: &tracing{provider: sdktrace.NewTracerProvider()}, wantRelay: true, wantErr: errNotStarted},
		{name: "started, the tracer's processor is fed", tracing: &tracing{provider: sdktrace.NewTracerProvider(), relay: relayInto(broadcastingSpanProcessor{recorder})}, wantRelay: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			relay := newRelay(tt.tracing)

			// Assert
			if !tt.wantRelay {
				assert.Nil(t, relay)
				return
			}
			require.NotNil(t, relay)
			err := relay(t.Context(), relayedSpan("plugin-op"))
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, recorder.Ended(), 1)
			assert.Equal(t, "plugin-op", recorder.Ended()[0].Name())
		})
	}
}

func relayedSpan(name string) []*tracepb.ResourceSpans {
	return []*tracepb.ResourceSpans{{ScopeSpans: []*tracepb.ScopeSpans{{Spans: []*tracepb.Span{{
		TraceId: make([]byte, 16), SpanId: []byte{1, 2, 3, 4, 5, 6, 7, 8}, Name: name,
	}}}}}}
}

func TestLoggerWithTrace(t *testing.T) {
	traceID := trace.TraceID{0x0a, 0xf7, 0x65, 0x19, 0x16, 0xcd, 0x43, 0xdd, 0x84, 0x48, 0xeb, 0x21, 0x1c, 0x80, 0x31, 0x9c}
	spanID := trace.SpanID{0xb7, 0xad, 0x6b, 0x71, 0x69, 0x20, 0x33, 0x31}
	tests := []struct {
		name string
		sc   trace.SpanContext
		want map[string]any
	}{
		{
			name: "the span's trace.id and span.id",
			sc:   trace.NewSpanContext(trace.SpanContextConfig{TraceID: traceID, SpanID: spanID, TraceFlags: trace.FlagsSampled}),
			want: map[string]any{"trace.id": "0af7651916cd43dd8448eb211c80319c", "span.id": "b7ad6b7169203331"},
		},
		{name: "no span, no fields", want: map[string]any{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			core, logs := observer.New(zap.DebugLevel)
			ctx := trace.ContextWithSpanContext(t.Context(), tt.sc)

			// Act
			LoggerWithTrace(ctx, zap.New(core)).Info("checked")

			// Assert
			require.Equal(t, 1, logs.Len())
			assert.Equal(t, tt.want, logs.All()[0].ContextMap())
		})
	}
}

func TestNewSDKTracerProvider(t *testing.T) {
	tests := []struct {
		name       string
		sampler    string
		samplerArg string
	}{
		{name: "every span sampled"},
		{name: "every span sampled, OTEL_TRACES_SAMPLER=always_off ignored", sampler: "always_off"},
		{name: "every span sampled, a ratio of 0 ignored", sampler: "traceidratio", samplerArg: "0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("OTEL_TRACES_SAMPLER", tt.sampler)
			t.Setenv("OTEL_TRACES_SAMPLER_ARG", tt.samplerArg)
			global := otel.GetTracerProvider()

			// Act
			provider := newSDKTracerProvider("sauron", "1.0.0")
			_, span := provider.Tracer("test").Start(t.Context(), "scenario")
			span.End()

			// Assert
			assert.NotEqual(t, global, provider, "a provider of its own")
			assert.Same(t, global, otel.GetTracerProvider(), "the global is left alone")
			assert.True(t, span.SpanContext().IsSampled())
			require.NoError(t, provider.Shutdown(t.Context()))
		})
	}
}
