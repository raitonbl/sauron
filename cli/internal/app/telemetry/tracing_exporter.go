package telemetry

import (
	"context"
	"fmt"
	"io"
	"os"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

const exporterEnv = "OTEL_TRACES_EXPORTER"

// newExporter writes spans, masked with mask, as OTLP JSON Lines to stderr, the writer the
// logger writes to, since stdout is the command's output.
func newExporter(ctx context.Context, mask *config.SecretMask, stderr io.Writer) (sdktrace.SpanExporter, error) {
	exporter, err := otlptrace.New(ctx, newSecretMaskingTraceClient(newSpanConsoleClient(stderr), mask))
	if err != nil {
		return nil, fmt.Errorf("tracing: console exporter: %w", err)
	}
	return exporter, nil
}

// enabled is true only for console: every other value is ignored.
func enabled() bool {
	return os.Getenv(exporterEnv) == "console"
}

func newProcessor(ctx context.Context, mask *config.SecretMask, stderr io.Writer) (sdktrace.SpanProcessor, error) {
	exporter, err := newExporter(ctx, mask, stderr)
	if err != nil {
		return nil, err
	}
	return sdktrace.NewBatchSpanProcessor(exporter), nil
}
