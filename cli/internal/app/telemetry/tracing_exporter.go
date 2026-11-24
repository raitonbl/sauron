package telemetry

import (
	"context"
	"fmt"
	"io"
	"os"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

const (
	protocolEnv       = "OTEL_EXPORTER_OTLP_PROTOCOL"
	tracesProtocolEnv = "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL"
)

// newExporter reads its other OTEL_EXPORTER_OTLP_* settings (endpoint, headers, timeout, TLS) from the
// environment, and masks what OTLP sends with mask; console writes spans as JSON, unmasked, to
// stderr, the writer the logger writes to, since stdout is the command's output.
func newExporter(ctx context.Context, mask config.SecretMask, stderr io.Writer) (sdktrace.SpanExporter, error) {
	switch name := os.Getenv(exporterEnv); name {
	case "otlp":
		return newOTLPExporter(ctx, mask)
	case "console":
		exporter, err := stdouttrace.New(stdouttrace.WithWriter(stderr))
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

func newOTLPExporter(ctx context.Context, mask config.SecretMask) (sdktrace.SpanExporter, error) {
	var client otlptrace.Client
	switch protocol := otlpProtocol(); protocol {
	case "http/protobuf":
		client = otlptracehttp.NewClient()
	case "grpc":
		client = otlptracegrpc.NewClient()
	default:
		return nil, fmt.Errorf("tracing: OTLP protocol %q: not grpc or http/protobuf", protocol)
	}
	exporter, err := otlptrace.New(ctx, newSecretMaskingTraceClient(client, mask))
	if err != nil {
		return nil, fmt.Errorf("tracing: otlp exporter: %w", err)
	}
	return exporter, nil
}

const exporterEnv = "OTEL_TRACES_EXPORTER"

func enabled() bool {
	v := os.Getenv(exporterEnv)
	return v != "" && v != "none"
}

func newProcessor(ctx context.Context, mask config.SecretMask, stderr io.Writer) (sdktrace.SpanProcessor, error) {
	exporter, err := newExporter(ctx, mask, stderr)
	if err != nil {
		return nil, err
	}
	return sdktrace.NewBatchSpanProcessor(exporter), nil
}
