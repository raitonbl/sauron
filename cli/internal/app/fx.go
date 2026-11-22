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
// the command loaded, the operating system's filesystem, telemetry, the HTTP client and
// the worker pool. What a command needs beyond it (the service layer, its use case) comes as opts.
func newFxOptions(build config.BuildInfo, cfg config.Configuration, opts ...fx.Option) fx.Option {
	return fx.Options(
		fx.Supply(build, cfg),
		fx.Provide(afero.NewOsFs, newHTTPClient, newPool),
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
		t      T
		tracer trace.Tracer
	)
	app := fx.New(graph, fx.Populate(&t), fx.Invoke(func(in struct {
		fx.In
		Tracer trace.Tracer `optional:"true"` // absent from a graph without telemetry
	}) {
		tracer = in.Tracer
	}))
	if err := app.Err(); err != nil {
		return fmt.Errorf("%w", dig.RootCause(err))
	}
	if err := app.Start(ctx); err != nil {
		return fmt.Errorf("start: %w", err)
	}
	if tracer == nil {
		tracer = noop.NewTracerProvider().Tracer("")
	}
	spanCtx, span := startCommand(ctx, tracer)
	err := fn(spanCtx, t)
	telemetry.End(span, err)
	if stopErr := app.Stop(context.WithoutCancel(ctx)); stopErr != nil {
		err = errors.Join(err, fmt.Errorf("stop: %w", stopErr))
	}
	return err
}
