package tracing

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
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
			t.Setenv(ExporterEnv, tt.exporter)

			// Act
			got := Enabled()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSetup(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
		wantSDK  bool
		wantErr  bool
	}{
		{name: "off leaves the no-op provider", exporter: "none"},
		{name: "an exporter installs the SDK provider", exporter: "console", wantSDK: true},
		{name: "an unknown exporter", exporter: "carrier-pigeon", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(ExporterEnv, tt.exporter)
			previous := otel.GetTracerProvider()
			t.Cleanup(func() { otel.SetTracerProvider(previous) })

			// Act
			shutdown, err := Setup(t.Context(), "hecate", "1.0.0")

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			_, isSDK := otel.GetTracerProvider().(*sdktrace.TracerProvider)
			assert.Equal(t, tt.wantSDK, isSDK)
			assert.ElementsMatch(t, []string{"traceparent", "tracestate", "baggage"}, otel.GetTextMapPropagator().Fields())
			require.NoError(t, shutdown(t.Context()))
		})
	}
}

func TestEnviron(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{
			name: "only the OTEL_* variables",
			env:  map[string]string{"OTEL_TRACES_EXPORTER": "otlp", "OTEL_EXPORTER_OTLP_ENDPOINT": "http://collector:4318", "HECATE_REPOSITORY_TOKEN": "secret"},
			want: []string{"OTEL_TRACES_EXPORTER=otlp", "OTEL_EXPORTER_OTLP_ENDPOINT=http://collector:4318"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			// Act
			got := Environ()

			// Assert
			for _, kv := range tt.want {
				assert.Contains(t, got, kv)
			}
			assert.NotContains(t, got, "HECATE_REPOSITORY_TOKEN=secret")
		})
	}
}

func TestHTTPClient(t *testing.T) {
	tests := []struct {
		name        string
		base        *http.Client
		wantTimeout time.Duration
	}{
		{name: "the default client"},
		{name: "keeps the base client's settings", base: &http.Client{Timeout: 3 * time.Second}, wantTimeout: 3 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			base := tt.base

			// Act
			got := HTTPClient(base)

			// Assert
			assert.IsType(t, &otelhttp.Transport{}, got.Transport)
			assert.Equal(t, tt.wantTimeout, got.Timeout)
			if base != nil {
				assert.Nil(t, base.Transport, "the base client is left as it was")
			}
		})
	}
}
