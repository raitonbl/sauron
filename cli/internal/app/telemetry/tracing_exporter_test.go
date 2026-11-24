package telemetry

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func TestNewExporter(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
		protocol string
		want     any
		// wantOut is in what the exporter writes of a span named "run" to the command's error output.
		wantOut string
		wantMsg string
	}{
		{name: "otlp over http/protobuf by default", exporter: "otlp", want: &otlptrace.Exporter{}},
		{name: "otlp over grpc", exporter: "otlp", protocol: "grpc", want: &otlptrace.Exporter{}},
		{name: "console writes to the command's error output", exporter: "console", want: &stdouttrace.Exporter{}, wantOut: `"Name":"run"`},
		{name: "an unknown exporter", exporter: "carrier-pigeon", wantMsg: `tracing: OTEL_TRACES_EXPORTER="carrier-pigeon": not otlp, console or none`},
		{name: "an unknown OTLP protocol", exporter: "otlp", protocol: "http/json", wantMsg: `tracing: OTLP protocol "http/json": not grpc or http/protobuf`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(exporterEnv, tt.exporter)
			t.Setenv(tracesProtocolEnv, tt.protocol)
			t.Setenv(protocolEnv, "")

			var stderr bytes.Buffer

			// Act
			got, err := newExporter(t.Context(), config.SecretMask{}, &stderr)

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.IsType(t, tt.want, got)
			if tt.wantOut != "" {
				require.NoError(t, got.ExportSpans(t.Context(), []sdktrace.ReadOnlySpan{tracetest.SpanStub{Name: "run"}.Snapshot()}))
				assert.Contains(t, stderr.String(), tt.wantOut)
			}
			require.NoError(t, got.Shutdown(t.Context()))
		})
	}
}

func TestOTLPProtocol(t *testing.T) {
	tests := []struct {
		name    string
		general string
		traces  string
		want    string
	}{
		{name: "http/protobuf by default", want: "http/protobuf"},
		{name: "the general setting", general: "grpc", want: "grpc"},
		{name: "the traces' own setting first", general: "http/protobuf", traces: "grpc", want: "grpc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(protocolEnv, tt.general)
			t.Setenv(tracesProtocolEnv, tt.traces)

			// Act
			got := otlpProtocol()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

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
			processor, err := newProcessor(t.Context(), config.SecretMask{}, io.Discard)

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
