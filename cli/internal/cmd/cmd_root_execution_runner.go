package cmd

import (
	"context"
	"fmt"
	"maps"

	"github.com/alitto/pond/v2"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin/process"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// executionRunner runs each execution in an application graph of its own, which shares only the server's pool
// tree, its locked error output and the process's step groups. The error returned is masked by the execution's own mask.
type executionRunner struct {
	appPondPool      pond.Pool
	scenarioPondPool pond.Pool
	pluginPondPool   pond.Pool
	suitePondPool    pond.Pool
	groups           *process.Groups
	build            config.BuildInfo
	cfg              config.Configuration
	stderr           zapcore.WriteSyncer
}

func newExecutionRunner(in struct {
	fx.In
	Build            config.BuildInfo
	Cfg              config.Configuration
	AppPondPool      pond.Pool           `name:"appPondPool"`
	ScenarioPondPool pond.Pool           `name:"scenarioPondPool"`
	PluginPondPool   pond.Pool           `name:"pluginPondPool"`
	SuitePondPool    pond.Pool           `name:"suitePondPool"`
	Stderr           zapcore.WriteSyncer `name:"stderr"`
	Groups           *process.Groups
}) service.Runner {
	return &executionRunner{
		build:            in.Build,
		cfg:              in.Cfg,
		appPondPool:      in.AppPondPool,
		scenarioPondPool: in.ScenarioPondPool,
		pluginPondPool:   in.PluginPondPool,
		suitePondPool:    in.SuitePondPool,
		stderr:           in.Stderr,
		groups:           in.Groups,
	}
}

// Run runs the plan under the server's configuration with the plan's parameters and concurrency.
func (r *executionRunner) Run(ctx context.Context, plan service.RunPlan) error {
	cfg := r.cfg
	cfg.Parameters = maps.Clone(plan.Parameters)
	cfg.Concurrency = plan.MaximumConcurrency
	return app.Execute(ctx, r.build, cfg, func(ctx context.Context, runner service.Runner) error {
		if err := runner.Run(ctx, plan); err != nil {
			return fmt.Errorf("run: %w", err)
		}
		return nil
	}, r.graph(plan.ID), app.WithTracing(), app.WithPondPools(r.appPondPool, r.scenarioPondPool, r.pluginPondPool, r.suitePondPool))
}

// graph is what one execution runs on: the scenario graph on the server's pool tree, logging with id.
func (r *executionRunner) graph(id string) fx.Option {
	return fx.Options(
		scenarioGraph(r.groups),
		fx.Decorate(fx.Annotate(func() zapcore.WriteSyncer { return r.stderr }, fx.ResultTags(`name:"stderr"`))),
		fx.Decorate(func(l *zap.Logger) *zap.Logger { return l.With(zap.String("execution.id", id)) }),
	)
}
