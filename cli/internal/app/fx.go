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

	"github.com/delfimarime/hecate/cli/internal/app/config"
	"github.com/delfimarime/hecate/cli/internal/app/telemetry"
)

// newFxOptions is the base graph every invocation shares: the build, the operating
// system's filesystem, the configuration, telemetry and the HTTP client. What a command
// needs beyond it (the engine, its use case, the configuration's sources) comes as opts.
func newFxOptions(build config.BuildInfo, opts ...fx.Option) fx.Option {
	return fx.Options(
		fx.Supply(build),
		fx.Provide(afero.NewOsFs, newHTTPClient),
		config.NewFxOptions(),
		telemetry.NewFxOptions(),
		fx.Options(opts...),
	)
}

// Execute creates the fx application of the base graph and opts, starts it, calls fn
// with the T it provides (a use case) and stops it.
func Execute[T any](ctx context.Context, build config.BuildInfo, fn func(context.Context, T) error, opts ...fx.Option) error {
	_, err := Invoke(ctx, build, func(ctx context.Context, t T) (struct{}, error) {
		return struct{}{}, fn(ctx, t)
	}, opts...)
	return err
}

// Invoke creates the fx application of the base graph and opts, starts it, calls fn with the T it
// provides (a use case) and stops it, returning fn's response R.
//
// A constructor that fails is reported by its own error, without fx's trace of the
// graph around it. The application is stopped even when fn fails, so the OnStop hooks
// (closing plugin processes, flushing the logger) always run.
func Invoke[T, R any](ctx context.Context, build config.BuildInfo, fn func(context.Context, T) (R, error), opts ...fx.Option) (R, error) {
	return invoke(ctx, newFxOptions(build, opts...), fn)
}

// invoke runs fn in the fx application of graph.
func invoke[T, R any](ctx context.Context, graph fx.Option, fn func(context.Context, T) (R, error)) (R, error) {
	var (
		t    T
		tp   trace.TracerProvider
		zero R
	)
	app := fx.New(graph, fx.Populate(&t), fx.Invoke(func(in struct {
		fx.In
		TracerProvider trace.TracerProvider `optional:"true"` // absent from a graph without telemetry
	}) {
		tp = in.TracerProvider
	}))
	if err := app.Err(); err != nil {
		return zero, fmt.Errorf("%w", dig.RootCause(err))
	}
	if err := app.Start(ctx); err != nil {
		return zero, fmt.Errorf("start: %w", err)
	}
	if tp == nil {
		tp = noop.NewTracerProvider()
	}
	spanCtx, span := startCommand(ctx, tp)
	r, err := fn(spanCtx, t)
	endCommand(span, err)
	if stopErr := app.Stop(context.WithoutCancel(ctx)); stopErr != nil {
		err = errors.Join(err, fmt.Errorf("stop: %w", stopErr))
	}
	return r, err
}
