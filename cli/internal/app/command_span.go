package app

import (
	"context"

	"go.opentelemetry.io/otel/trace"
)

type commandKey struct{}

func WithCommand(ctx context.Context, path string) context.Context {
	return context.WithValue(ctx, commandKey{}, path)
}

func commandOf(ctx context.Context) string {
	if path, ok := ctx.Value(commandKey{}).(string); ok && path != "" {
		return path
	}
	return "sauron"
}

// startCommand opens one trace per invocation, under which every call the command makes nests.
func startCommand(ctx context.Context, tracer trace.Tracer) (context.Context, trace.Span) {
	return tracer.Start(ctx, commandOf(ctx))
}
