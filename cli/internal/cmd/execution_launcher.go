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
// server's pool tree (app.WithGlobalPool) and its locked error output. The error returned is masked by the execution's own mask.
func newRunnerFactory(in struct {
	fx.In
	Build     config.BuildInfo
	Global    pond.Pool `name:"global"`
	Scenarios pond.Pool `name:"scenarios"`
	Plugins   pond.Pool `name:"plugins"`
	Suites    pond.Pool `name:"suites"`
	Stderr    zapcore.WriteSyncer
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
			app.WithGlobalPool(in.Global, in.Scenarios, in.Plugins, in.Suites),
			fx.Decorate(func() zapcore.WriteSyncer { return in.Stderr }),
			fx.Decorate(func(l *zap.Logger) *zap.Logger { return l.With(zap.String("execution.id", plan.ID)) }),
		)
		return result, err
	}
}
