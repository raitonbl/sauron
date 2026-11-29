package cmd

import (
	"context"
	"fmt"

	"github.com/alitto/pond/v2"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/discovery"
	"github.com/raitonbl/sauron/cli/internal/service/execution"
	"github.com/raitonbl/sauron/cli/internal/usecase"
)

// newRunnerFactory runs each execution in an application graph of its own, which shares only the
// server's root pool and its locked error output. The error returned is masked by the execution's own mask.
func newRunnerFactory(in struct {
	fx.In
	Build  config.BuildInfo
	Root   pond.Pool `name:"root"`
	Stderr zapcore.WriteSyncer
}) service.RunnerFactory {
	return func(ctx context.Context, cfg config.Configuration, plan service.ExecutionPlan) (*service.ExecutionResult, error) {
		var result *service.ExecutionResult
		err := app.Execute(ctx, in.Build, cfg, func(ctx context.Context, r service.Runner) error {
			var err error
			result, err = r.Run(ctx, plan)
			if err != nil {
				return fmt.Errorf("run: %w", err)
			}
			return nil
		},
			usecase.NewRunnerFxOptions(),
			discovery.NewFxOptions(),
			execution.NewFxOptions(),
			app.WithRootPool(in.Root),
			fx.Decorate(func() zapcore.WriteSyncer { return in.Stderr }),
			fx.Decorate(func(l *zap.Logger) *zap.Logger { return l.With(zap.String("execution.id", plan.ID)) }),
		)
		return result, err
	}
}
