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

// stopTimeout bounds a graph's stop: a task that never ends fails the command instead of hanging it.
const stopTimeout = 15 * time.Second

type Option func(*fxOptions)

type fxOptions struct {
	tracing                                                      bool
	appPondPool, scenarioPondPool, pluginPondPool, suitePondPool pond.Pool
}

// WithTracing records the graph's spans: see telemetry.WithTracing.
func WithTracing() Option {
	return func(o *fxOptions) { o.tracing = true }
}

// WithPondPools makes the graph run on the pool tree another graph built, which this graph then never stops: the
// graph's own pools are never built.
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

// newHookedAppPondPool's stop waits for every task of the tree.
func newHookedAppPondPool(lc fx.Lifecycle) pond.Pool {
	p := newAppPondPool()
	lc.Append(fx.StopHook(p.StopAndWait))
	return p
}

// newHookedHTTPClient closes the transport's idle connections on stop.
func newHookedHTTPClient(lc fx.Lifecycle, cfg config.Configuration, logger *zap.Logger, tp trace.TracerProvider) (*http.Client, error) {
	client, transport, err := newHTTPClient(cfg, logger, tp)
	if err != nil {
		return nil, err
	}
	lc.Append(fx.StopHook(transport.CloseIdleConnections))
	return client, nil
}

// A constructor that fails is reported by its own error, without fx's trace of the graph around it.
// The application is stopped even when fn fails, so the OnStop hooks (closing plugin processes,
// flushing the logger) always run. The graph's one mask, which every output masks with and which
// takes the secrets the graph learns, also masks the error returned.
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
