package app

import (
	"context"
	"errors"
	"fmt"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/dig"
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
)

func newFxOptions(build config.BuildInfo, cfg config.Configuration, opts ...fx.Option) fx.Option {
	return fx.Options(
		fx.Supply(build, cfg),
		fx.Provide(newHTTPClient, newPool),
		telemetry.NewFxOptions(),
		fx.Options(opts...),
	)
}

// A constructor that fails is reported by its own error, without fx's trace of the graph around it.
// The application is stopped even when fn fails, so the OnStop hooks (closing plugin processes,
// flushing the logger) always run.
func Execute[T any](ctx context.Context, build config.BuildInfo, cfg config.Configuration, fn func(context.Context, T) error, opts ...fx.Option) error {
	return invoke(ctx, newFxOptions(build, cfg, opts...), fn)
}

func invoke[T any](ctx context.Context, graph fx.Option, fn func(context.Context, T) error) error {
	var (
		t      T
		tracer trace.Tracer
	)
	app := fx.New(graph, fx.Populate(&t, &tracer))
	if err := app.Err(); err != nil {
		return fmt.Errorf("%w", dig.RootCause(err))
	}
	if err := app.Start(ctx); err != nil {
		return fmt.Errorf("start: %w", err)
	}
	spanCtx, span := startCommand(ctx, tracer)
	err := fn(spanCtx, t)
	telemetry.End(span, err)
	if stopErr := app.Stop(context.WithoutCancel(ctx)); stopErr != nil {
		err = errors.Join(err, fmt.Errorf("stop: %w", stopErr))
	}
	return err
}
