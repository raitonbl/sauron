package cmd

import (
	"context"

	"github.com/alitto/pond/v2"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/raitonbl/sauron/cli/internal/app"
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service/discovery"
	"github.com/raitonbl/sauron/cli/internal/service/execution"
	"github.com/raitonbl/sauron/cli/internal/usecase"
)

// newExecutionLauncher runs each execution in an application graph of its own, which shares only the
// server's root pool and its locked error output. The error returned is masked by the execution's own mask.
func newExecutionLauncher(in struct {
	fx.In
	Build  config.BuildInfo
	Root   pond.Pool `name:"root"`
	Stderr zapcore.WriteSyncer
}) usecase.ExecutionLauncher {
	return func(ctx context.Context, cfg config.Configuration, req usecase.RunRequest) (*usecase.RunResult, error) {
		var result *usecase.RunResult
		err := app.Execute(ctx, in.Build, cfg, func(ctx context.Context, uc usecase.UseCase[usecase.RunRequest, *usecase.RunResult]) error {
			var err error
			result, err = uc.Execute(ctx, req)
			return err
		},
			usecase.NewRunFxOptions(),
			discovery.NewFxOptions(),
			execution.NewFxOptions(),
			app.WithRootPool(in.Root),
			fx.Decorate(func() zapcore.WriteSyncer { return in.Stderr }),
			fx.Decorate(func(l *zap.Logger) *zap.Logger { return l.With(zap.String("execution.id", req.ID)) }),
		)
		return result, err
	}
}
