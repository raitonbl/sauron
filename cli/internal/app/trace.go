package app

import (
	"context"

	"go.opentelemetry.io/otel/trace"
)

const tracerName = "github.com/delfimarime/sauron/cli/internal/app"

type commandKey struct{}

// WithCommand records the command path ("sauron run") the root span is named after.
func WithCommand(ctx context.Context, path string) context.Context {
	return context.WithValue(ctx, commandKey{}, path)
}

// commandOf is the command path WithCommand recorded, "sauron" without one.
func commandOf(ctx context.Context) string {
	if path, ok := ctx.Value(commandKey{}).(string); ok && path != "" {
		return path
	}
	return "sauron"
}

// startCommand opens the root span of the command in ctx: one trace per invocation,
// under which every call the command makes nests.
func startCommand(ctx context.Context, tp trace.TracerProvider) (context.Context, trace.Span) {
	return tp.Tracer(tracerName).Start(ctx, commandOf(ctx))
}
