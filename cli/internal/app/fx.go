package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/afero"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/dig"
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
)

// newFxOptions is the base graph every invocation shares: the build, the configuration
// the command loaded, the operating system's filesystem, telemetry and the HTTP client.
// What a command needs beyond it (the engine, its use case) comes as opts.
func newFxOptions(build config.BuildInfo, cfg config.Configuration, opts ...fx.Option) fx.Option {
	return fx.Options(
		fx.Supply(build, cfg),
		fx.Provide(afero.NewOsFs, newHTTPClient),
		telemetry.NewFxOptions(),
		fx.Options(opts...),
	)
}

// Execute creates the fx application of the base graph, supplied with cfg, and opts,
// starts it, calls fn with the T it provides (a use case) and stops it.
//
// A constructor that fails is reported by its own error, without fx's trace of the
// graph around it. The application is stopped even when fn fails, so the OnStop hooks
// (closing plugin processes, flushing the logger) always run.
func Execute[T any](ctx context.Context, build config.BuildInfo, cfg config.Configuration, fn func(context.Context, T) error, opts ...fx.Option) error {
	return invoke(ctx, newFxOptions(build, cfg, opts...), fn)
}

// invoke runs fn in the fx application of graph.
func invoke[T any](ctx context.Context, graph fx.Option, fn func(context.Context, T) error) error {
	var (
		t  T
		tp trace.TracerProvider
	)
	app := fx.New(graph, fx.Populate(&t), fx.Invoke(func(in struct {
		fx.In
		TracerProvider trace.TracerProvider `optional:"true"` // absent from a graph without telemetry
	}) {
		tp = in.TracerProvider
	}))
	if err := app.Err(); err != nil {
		return fmt.Errorf("%w", dig.RootCause(err))
	}
	if err := app.Start(ctx); err != nil {
		return fmt.Errorf("start: %w", err)
	}
	if tp == nil {
		tp = noop.NewTracerProvider()
	}
	spanCtx, span := startCommand(ctx, tp)
	err := fn(spanCtx, t)
	telemetry.End(span, err)
	if stopErr := app.Stop(context.WithoutCancel(ctx)); stopErr != nil {
		err = errors.Join(err, fmt.Errorf("stop: %w", stopErr))
	}
	return err
}
