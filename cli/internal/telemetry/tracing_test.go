package telemetry

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"go.uber.org/fx/fxtest"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

func TestNewTracer(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
		wantSDK  bool
		wantErr  string
	}{
		{name: "off by default, a no-op provider", exporter: ""},
		{name: "on with an exporter, processed once started", exporter: "console", wantSDK: true},
		{name: "an unknown exporter fails the start", exporter: "carrier-pigeon", wantSDK: true, wantErr: "telemetry: tracing:"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(tracing.ExporterEnv, tt.exporter)
			global := otel.GetTracerProvider()
			lc := fxtest.NewLifecycle(t)

			// Act
			tracer := newTracer(lc, build)
			err := lc.Start(t.Context())

			// Assert
			_, isSDK := tracer.TracerProvider.(*sdktrace.TracerProvider)
			assert.Equal(t, tt.wantSDK, isSDK)
			assert.Equal(t, tracer.TracerProvider, newTracerProvider(tracer))
			assert.Same(t, global, otel.GetTracerProvider(), "never the global")
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantSDK, tracer.processor != nil)
			require.NoError(t, lc.Stop(t.Context()))
		})
	}
}

func TestNewRelay(t *testing.T) {
	tests := []struct {
		name      string
		tracer    *Tracer
		wantRelay bool
		wantErr   error
	}{
		{name: "traces off, no relay", tracer: &Tracer{TracerProvider: noop.NewTracerProvider()}},
		{name: "before the start", tracer: &Tracer{TracerProvider: sdktrace.NewTracerProvider()}, wantRelay: true, wantErr: errNotStarted},
		{name: "started, the tracer's processor is fed", tracer: &Tracer{TracerProvider: sdktrace.NewTracerProvider(), processor: tracetest.NewSpanRecorder()}, wantRelay: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			relay := newRelay(tt.tracer)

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
			recorder, _ := tt.tracer.processor.(*tracetest.SpanRecorder)
			require.Len(t, recorder.Ended(), 1)
			assert.Equal(t, "plugin-op", recorder.Ended()[0].Name())
		})
	}
}

// relayedSpan is one span another process recorded, in OTLP.
func relayedSpan(name string) []*tracepb.ResourceSpans {
	return []*tracepb.ResourceSpans{{ScopeSpans: []*tracepb.ScopeSpans{{Spans: []*tracepb.Span{{
		TraceId: make([]byte, 16), SpanId: []byte{1, 2, 3, 4, 5, 6, 7, 8}, Name: name,
	}}}}}}
}

func TestWithTrace(t *testing.T) {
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
			WithTrace(ctx, zap.New(core)).Info("checked")

			// Assert
			require.Equal(t, 1, logs.Len())
			assert.Equal(t, tt.want, logs.All()[0].ContextMap())
		})
	}
}
