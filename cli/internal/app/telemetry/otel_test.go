package telemetry

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestEnabled(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
		want     bool
	}{
		{name: "unset is off"},
		{name: "none is off", exporter: "none"},
		{name: "an exporter is on", exporter: "otlp", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(exporterEnv, tt.exporter)

			// Act
			got := enabled()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewProvider(t *testing.T) {
	// Arrange
	global := otel.GetTracerProvider()

	// Act
	provider := newProvider("sauron", "1.0.0")

	// Assert
	assert.NotEqual(t, global, provider, "a provider of its own")
	assert.Same(t, global, otel.GetTracerProvider(), "the global is left alone")
	require.NoError(t, provider.Shutdown(t.Context()))
}

func TestNewProcessor(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
		wantMsg  string
	}{
		{name: "the exporter the environment names", exporter: "console"},
		{name: "an unknown exporter", exporter: "carrier-pigeon", wantMsg: `tracing: OTEL_TRACES_EXPORTER="carrier-pigeon": not otlp, console or none`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(exporterEnv, tt.exporter)

			// Act
			processor, err := newProcessor(t.Context())

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			require.NoError(t, processor.Shutdown(t.Context()))
		})
	}
}

func TestHTTPTransport(t *testing.T) {
	// Arrange
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	var traceparent string
	next := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		traceparent = req.Header.Get("traceparent")
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: req}, nil
	})
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://gitlab.local/api/v4/projects", nil)
	require.NoError(t, err)

	// Act
	resp, err := httpTransport(next, tp).RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	// Assert
	require.Len(t, recorder.Ended(), 1, "the span is tp's")
	assert.Contains(t, traceparent, recorder.Ended()[0].SpanContext().TraceID().String(), "the trace context is sent")
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }
