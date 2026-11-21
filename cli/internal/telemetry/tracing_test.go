package telemetry

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/delfimarime/hecate/cli/pkg/kit/tracing"
)

func TestNewTracing(t *testing.T) {
	tests := []struct {
		name      string
		exporter  string
		wantSDK   bool
		wantRelay bool
		wantErr   bool
	}{
		{name: "off by default, no relay", exporter: ""},
		{name: "on with an exporter, flushed on stop", exporter: "console", wantSDK: true, wantRelay: true},
		{name: "an unknown exporter fails the start", exporter: "carrier-pigeon", wantRelay: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("OTEL_TRACES_EXPORTER", tt.exporter)
			previous := otel.GetTracerProvider()
			t.Cleanup(func() { otel.SetTracerProvider(previous) })
			var relay tracing.Relay
			app := fx.New(fx.NopLogger, fx.Supply(build), fx.Provide(newTracing), fx.Populate(&relay))
			require.NoError(t, app.Err())
			if tt.wantRelay {
				require.NotNil(t, relay)
				assert.ErrorIs(t, relay(t.Context(), nil), errNotStarted)
			} else {
				assert.Nil(t, relay)
			}

			// Act
			err := app.Start(t.Context())

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			_, isSDK := otel.GetTracerProvider().(*sdktrace.TracerProvider)
			assert.Equal(t, tt.wantSDK, isSDK)
			if relay != nil {
				assert.NoError(t, relay(t.Context(), nil), "started: the relay forwards")
			}
			require.NoError(t, app.Stop(t.Context()))
		})
	}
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
