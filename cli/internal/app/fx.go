package app

import (
	"net/http"

	"github.com/alitto/pond/v2"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/fx"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
)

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

// The base graph every command's graph is built on. Its one mask is the command's: every output masks with it.
func NewFxOption(build config.BuildInfo, cfg config.Configuration, opts ...Option) fx.Option {
	var o fxOptions
	for _, opt := range opts {
		opt(&o)
	}
	var telemetryOpts []telemetry.Option
	if o.tracing {
		telemetryOpts = append(telemetryOpts, telemetry.WithTracing())
	}
	return fx.Options(
		fx.Supply(build, cfg),
		fx.Provide(config.NewSecretMask, newHookedHTTPClient),
		pondPools(o),
		telemetry.NewFxOption(telemetryOpts...),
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
