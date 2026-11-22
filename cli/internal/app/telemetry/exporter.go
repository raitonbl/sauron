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
	// protocolEnv and tracesProtocolEnv choose the OTLP transport, the traces' own first.
	protocolEnv       = "OTEL_EXPORTER_OTLP_PROTOCOL"
	tracesProtocolEnv = "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL"
)

// newExporter is the exporter OTEL_TRACES_EXPORTER names:
//
//   - otlp: OTLP over the protocol OTEL_EXPORTER_OTLP_TRACES_PROTOCOL or
//     OTEL_EXPORTER_OTLP_PROTOCOL names, grpc or http/protobuf (the default, as the
//     specification says). The exporter reads its other OTEL_EXPORTER_OTLP_* settings
//     (endpoint, headers, timeout, TLS) itself;
//   - console: spans as JSON on stderr, beside the logs; stdout is the command's output.
func newExporter(ctx context.Context) (sdktrace.SpanExporter, error) {
	switch name := os.Getenv(ExporterEnv); name {
	case "otlp":
		return newOTLPExporter(ctx)
	case "console":
		exporter, err := stdouttrace.New(stdouttrace.WithWriter(os.Stderr))
		if err != nil {
			return nil, fmt.Errorf("tracing: console exporter: %w", err)
		}
		return exporter, nil
	default:
		return nil, fmt.Errorf("tracing: %s=%q: not otlp, console or none", ExporterEnv, name)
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
