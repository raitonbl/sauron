package cmd

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "github.com/delfimarime/hecate/cli/internal/cmd"

type commandKey struct{}

// withCommand records the command path ("hecate run") the root span is named after.
func withCommand(ctx context.Context, path string) context.Context {
	return context.WithValue(ctx, commandKey{}, path)
}

// commandOf is the command path withCommand recorded, "hecate" without one.
func commandOf(ctx context.Context) string {
	if path, ok := ctx.Value(commandKey{}).(string); ok && path != "" {
		return path
	}
	return "hecate"
}

// startCommand opens the root span of the command in ctx: one trace per invocation,
// under which every call the command makes nests.
func startCommand(ctx context.Context) (context.Context, trace.Span) {
	return otel.Tracer(tracerName).Start(ctx, commandOf(ctx))
}

// endCommand closes span, marking it failed with err when there is one.
func endCommand(span trace.Span, err error) {
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	span.End()
}
