package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/alitto/pond/v2"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/dig"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
)

// stopTimeout bounds a graph's stop: a task that never ends fails the command instead of hanging it.
const stopTimeout = 15 * time.Second

func newFxOptions(build config.BuildInfo, cfg config.Configuration, mask *config.SecretMask, opts ...fx.Option) fx.Option {
	return fx.Options(
		fx.Supply(build, cfg, mask),
		fx.Provide(
			newHTTPClient,
			fx.Annotate(newGlobalPool, fx.ResultTags(`name:"global"`)),
			fx.Annotate(newScenariosPool, fx.ParamTags(`name:"global"`), fx.ResultTags(`name:"scenarios"`)),
			fx.Annotate(newPluginsPool, fx.ParamTags(`name:"global"`), fx.ResultTags(`name:"plugins"`)),
			fx.Annotate(newSuitesPool, fx.ParamTags(`name:"global"`), fx.ResultTags(`name:"suites"`)),
		),
		telemetry.NewFxOptions(),
		fx.Options(opts...),
	)
}

// WithGlobalPool makes the graph run on the pool tree another graph built, which this graph then never stops.
// Decorators without parameters replace the values: the graph's own pools are never built.
func WithGlobalPool(global, scenarios, plugins, suites pond.Pool) fx.Option {
	return fx.Options(
		fx.Decorate(fx.Annotate(func() pond.Pool { return global }, fx.ResultTags(`name:"global"`))),
		fx.Decorate(fx.Annotate(func() pond.Pool { return scenarios }, fx.ResultTags(`name:"scenarios"`))),
		fx.Decorate(fx.Annotate(func() pond.Pool { return plugins }, fx.ResultTags(`name:"plugins"`))),
		fx.Decorate(fx.Annotate(func() pond.Pool { return suites }, fx.ResultTags(`name:"suites"`))),
	)
}

// A constructor that fails is reported by its own error, without fx's trace of the graph around it.
// The application is stopped even when fn fails, so the OnStop hooks (closing plugin processes,
// flushing the logger) always run. The graph's one mask, which every output masks with and which
// takes the secrets the graph learns, also masks the error returned.
func Execute[T any](ctx context.Context, build config.BuildInfo, cfg config.Configuration, fn func(context.Context, T) error, opts ...fx.Option) error {
	mask := config.NewSecretMask(cfg)
	return mask.MaskError(invoke(ctx, newFxOptions(build, cfg, mask, opts...), fn))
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
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	if stopErr := app.Stop(stopCtx); stopErr != nil {
		err = errors.Join(err, fmt.Errorf("stop: %w", stopErr))
	}
	return err
}
