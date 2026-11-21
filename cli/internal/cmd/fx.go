package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/afero"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/dig"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/config"
	"github.com/delfimarime/hecate/cli/internal/engine"
	"github.com/delfimarime/hecate/cli/internal/telemetry"
	runcase "github.com/delfimarime/hecate/cli/internal/usecase/run"
	validatecase "github.com/delfimarime/hecate/cli/internal/usecase/validate"
)

// newFxOptions is the dependency graph of the commands that execute a use case. Only
// the build and the configuration's sources come from outside; fx builds the rest, and
// only what the requested use case needs.
func newFxOptions(build config.BuildInfo, opts ...config.Option) fx.Option {
	return fx.Options(
		fx.Provide(afero.NewOsFs),
		config.NewFxOptions(build, opts...),
		telemetry.NewFxOptions(),
		engine.NewFxOptions(),
		runcase.NewFxOptions(),
		validatecase.NewFxOptions(),
	)
}

// Execute creates the fx application from opts, starts it, calls fn with the T it
// provides (a use case) and stops it.
func Execute[T any](ctx context.Context, opts fx.Option, fn func(context.Context, T) error) error {
	_, err := Invoke(ctx, opts, func(ctx context.Context, t T) (struct{}, error) {
		return struct{}{}, fn(ctx, t)
	})
	return err
}

// Invoke creates the fx application from opts, starts it, calls fn with the T it
// provides (a use case) and stops it, returning fn's response R.
//
// A constructor that fails is reported by its own error, without fx's trace of the
// graph around it. The application is stopped even when fn fails, so the OnStop hooks
// (closing plugin processes, flushing the logger) always run.
func Invoke[T, R any](ctx context.Context, opts fx.Option, fn func(context.Context, T) (R, error)) (R, error) {
	var (
		t    T
		tp   trace.TracerProvider
		zero R
	)
	app := fx.New(opts, fx.Populate(&t), fx.Invoke(func(in struct {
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
