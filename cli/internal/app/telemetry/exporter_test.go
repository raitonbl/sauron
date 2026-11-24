package telemetry

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
)

func TestNewExporter(t *testing.T) {
	tests := []struct {
		name     string
		exporter string
		protocol string
		want     any
		wantMsg  string
	}{
		{name: "otlp over http/protobuf by default", exporter: "otlp", want: &otlptrace.Exporter{}},
		{name: "otlp over grpc", exporter: "otlp", protocol: "grpc", want: &otlptrace.Exporter{}},
		{name: "console", exporter: "console", want: &stdouttrace.Exporter{}},
		{name: "an unknown exporter", exporter: "carrier-pigeon", wantMsg: `tracing: OTEL_TRACES_EXPORTER="carrier-pigeon": not otlp, console or none`},
		{name: "an unknown OTLP protocol", exporter: "otlp", protocol: "http/json", wantMsg: `tracing: OTLP protocol "http/json": not grpc or http/protobuf`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv(exporterEnv, tt.exporter)
			t.Setenv(tracesProtocolEnv, tt.protocol)
			t.Setenv(protocolEnv, "")

			// Act
			got, err := newExporter(t.Context())

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.IsType(t, tt.want, got)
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
