package telemetry

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func TestNewFxOptions(t *testing.T) {
	tests := []struct {
		name    string
		level   string
		wantMsg string
	}{
		{name: "provides the logger, the tracer and an http.client option", level: "error"},
		{name: "fails the graph on a bad level", level: "loud", wantMsg: "telemetry: log level"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var (
				logger  *zap.Logger
				tracer  trace.Tracer
				options []func(*http.Client)
			)
			app := fx.New(fx.Supply(build, newConfiguration(tt.level), new(config.SecretMask)), NewFxOptions(), fx.Populate(&logger, &tracer), fx.Invoke(func(in struct {
				fx.In
				Options []func(*http.Client) `group:"http.client"`
			}) {
				options = in.Options
			}))

			// Act
			err := app.Err()

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.NotNil(t, logger)
			assert.NotNil(t, tracer)
			assert.Len(t, options, 1)
		})
	}
}

func TestWithTracing(t *testing.T) {
	t.Run("without it, a no-op provider and no relay, whatever the environment", func(t *testing.T) {
		// Arrange
		t.Setenv(exporterEnv, "console")
		var graph struct {
			fx.In
			Provider trace.TracerProvider
			Relay    Relay
		}
		app := fx.New(fx.Supply(build, newConfiguration("error"), new(config.SecretMask)), NewFxOptions(), fx.Populate(&graph))

		// Act
		err := app.Start(t.Context())

		// Assert
		require.NoError(t, err)
		_, isSDK := graph.Provider.(*sdktrace.TracerProvider)
		assert.False(t, isSDK)
		assert.Nil(t, graph.Relay)
		require.NoError(t, app.Stop(t.Context()))
	})

	tests := []struct {
		name     string
		exporter string
	}{
		{name: "with it and no exporter, spans reach the files only"},
		{name: "with it and none, spans reach the files only", exporter: "none"},
		{name: "with it and otlp, spans reach the files only", exporter: "otlp"},
		{name: "with it and an unknown exporter, spans reach the files only", exporter: "carrier-pigeon"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(exporterEnv, tt.exporter)
			root := t.TempDir()
			var graph struct {
				fx.In
				Tracer trace.Tracer
				Relay  Relay
				Router *TraceFileRouter
			}
			app := fx.New(fx.Supply(build, newConfiguration("error"), new(config.SecretMask)), NewFxOptions(), WithTracing(), fx.Populate(&graph))
			require.NoError(t, app.Err())

			// Act
			err := app.Start(t.Context())

			// Assert
			require.NoError(t, err)
			require.NoError(t, graph.Router.Open("", root))
			require.NotNil(t, graph.Relay)
			require.NoError(t, graph.Relay(t.Context(), relayed(&tracepb.Span{TraceId: relayTraceID, SpanId: relaySpanID, Name: "plugin-op"})))
			_, span := graph.Tracer.Start(t.Context(), "run")
			span.End()
			require.NoError(t, app.Stop(t.Context()))
			assert.Equal(t, []string{"plugin-op", "run"}, namesIn(t, root), "the run's file, complete once stopped")
		})
	}
}
