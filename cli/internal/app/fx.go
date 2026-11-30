package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/alitto/pond/v2"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/dig"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
)

// Bounds a graph's stop: a task that never ends fails the command instead of hanging it.
const stopTimeout = 15 * time.Second

type Option func(*fxOptions)

type fxOptions struct {
	tracing                                                      bool
	appPondPool, scenarioPondPool, pluginPondPool, suitePondPool pond.Pool
}

func WithTracing() Option {
	return func(o *fxOptions) { o.tracing = true }
}

// The graph runs on these pools, built by another graph, and never stops them; it builds none of its own.
func WithPondPools(appPondPool, scenarioPondPool, pluginPondPool, suitePondPool pond.Pool) Option {
	return func(o *fxOptions) {
		o.appPondPool, o.scenarioPondPool, o.pluginPondPool, o.suitePondPool = appPondPool, scenarioPondPool, pluginPondPool, suitePondPool
	}
}

func newFxOption(build config.BuildInfo, cfg config.Configuration, mask *config.SecretMask, graph fx.Option, opts ...Option) fx.Option {
	var o fxOptions
	for _, opt := range opts {
		opt(&o)
	}
	var telemetryOpts []telemetry.Option
	if o.tracing {
		telemetryOpts = append(telemetryOpts, telemetry.WithTracing())
	}
	return fx.Options(
		fx.Supply(build, cfg, mask),
		fx.Provide(newHookedHTTPClient),
		pondPools(o),
		telemetry.NewFxOption(telemetryOpts...),
		graph,
	)
}

func pondPools(o fxOptions) fx.Option {
	if o.appPondPool != nil {
		return fx.Provide(
			pondPool(o.appPondPool, "appPondPool"),
			pondPool(o.scenarioPondPool, "scenarioPondPool"),
			pondPool(o.pluginPondPool, "pluginPondPool"),
			pondPool(o.suitePondPool, "suitePondPool"),
		)
	}
	return fx.Provide(
		// The app pool is built before its subpools, so it stops after everything that submits to them.
		fx.Annotate(newHookedAppPondPool, fx.ResultTags(`name:"appPondPool"`)),
		fx.Annotate(newScenarioPondPool, fx.ResultTags(`name:"scenarioPondPool"`)),
		fx.Annotate(newPluginPondPool, fx.ResultTags(`name:"pluginPondPool"`)),
		fx.Annotate(newSuitePondPool, fx.ResultTags(`name:"suitePondPool"`)),
	)
}

func pondPool(p pond.Pool, name string) any {
	return fx.Annotate(func() pond.Pool { return p }, fx.ResultTags(`name:"`+name+`"`))
}

func newHookedAppPondPool(lc fx.Lifecycle) pond.Pool {
	p := newAppPondPool()
	lc.Append(fx.StopHook(p.StopAndWait))
	return p
}

func newHookedHTTPClient(lc fx.Lifecycle, cfg config.Configuration, logger *zap.Logger, tp trace.TracerProvider) (*http.Client, error) {
	transport, err := newTransport(cfg.HTTP, logger)
	if err != nil {
		return nil, err
	}
	c := newHTTPClient(transport, logger, tp)
	lc.Append(fx.StopHook(transport.CloseIdleConnections))
	return c, nil
}

// Starts the graph, calls fn, then stops the graph even when fn fails, so every stop hook runs. A
// constructor that fails is reported by its own error, without the graph's trace; the error
// returned is masked with the graph's mask.
func Execute[T any](ctx context.Context, build config.BuildInfo, cfg config.Configuration, fn func(context.Context, T) error, graph fx.Option, opts ...Option) error {
	mask := config.NewSecretMask(cfg)
	return mask.MaskError(invoke(ctx, newFxOption(build, cfg, mask, graph, opts...), fn))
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
	spanCtx, span := startCommandSpan(ctx, tracer)
	err := fn(spanCtx, t)
	telemetry.End(span, err)
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopTimeout)
	defer cancel()
	if stopErr := app.Stop(stopCtx); stopErr != nil {
		err = errors.Join(err, fmt.Errorf("stop: %w", stopErr))
	}
	return err
}
