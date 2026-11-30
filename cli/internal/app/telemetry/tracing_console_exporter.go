package telemetry

import (
	"context"
	"fmt"
	"io"
	"os"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

const tracesExporterEnv = "OTEL_TRACES_EXPORTER"

// Writes to stderr, the writer the logger writes to, since stdout is the command's output.
func newConsoleExporter(ctx context.Context, mask *config.SecretMask, stderr io.Writer) (sdktrace.SpanExporter, error) {
	exporter, err := otlptrace.New(ctx, newSecretMaskingTraceClient(newSpanConsoleClient(stderr), mask))
	if err != nil {
		return nil, fmt.Errorf("tracing: console exporter: %w", err)
	}
	return exporter, nil
}

// True only for console: every other value is ignored.
func consoleExporterEnabled() bool {
	return os.Getenv(tracesExporterEnv) == "console"
}

func newConsoleSpanProcessor(ctx context.Context, mask *config.SecretMask, stderr io.Writer) (sdktrace.SpanProcessor, error) {
	exporter, err := newConsoleExporter(ctx, mask, stderr)
	if err != nil {
		return nil, err
	}
	return sdktrace.NewBatchSpanProcessor(exporter), nil
}
