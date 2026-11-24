package telemetry

import (
	"context"
	"fmt"
	"os"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const (
	protocolEnv       = "OTEL_EXPORTER_OTLP_PROTOCOL"
	tracesProtocolEnv = "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL"
)

// newExporter reads its other OTEL_EXPORTER_OTLP_* settings (endpoint, headers, timeout, TLS) from the
// environment; console writes spans as JSON on stderr, since stdout is the command's output.
func newExporter(ctx context.Context) (sdktrace.SpanExporter, error) {
	switch name := os.Getenv(exporterEnv); name {
	case "otlp":
		return newOTLPExporter(ctx)
	case "console":
		exporter, err := stdouttrace.New(stdouttrace.WithWriter(os.Stderr))
		if err != nil {
			return nil, fmt.Errorf("tracing: console exporter: %w", err)
		}
		return exporter, nil
	default:
		return nil, fmt.Errorf("tracing: %s=%q: not otlp, console or none", exporterEnv, name)
	}
}

// otlpProtocol is the OTLP protocol of traces: the traces' own setting, else the
// general one, else http/protobuf.
func otlpProtocol() string {
	if p := os.Getenv(tracesProtocolEnv); p != "" {
		return p
	}
	if p := os.Getenv(protocolEnv); p != "" {
		return p
	}
	return "http/protobuf"
}

func newOTLPExporter(ctx context.Context) (sdktrace.SpanExporter, error) {
	switch protocol := otlpProtocol(); protocol {
	case "http/protobuf":
		exporter, err := otlptracehttp.New(ctx)
		if err != nil {
			return nil, fmt.Errorf("tracing: otlp http exporter: %w", err)
		}
		return exporter, nil
	case "grpc":
		exporter, err := otlptracegrpc.New(ctx)
		if err != nil {
			return nil, fmt.Errorf("tracing: otlp grpc exporter: %w", err)
		}
		return exporter, nil
	default:
		return nil, fmt.Errorf("tracing: OTLP protocol %q: not grpc or http/protobuf", protocol)
	}
}
