package integration

import (
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/integration/builtin"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
)

func NewFxOptions() fx.Option {
	return fx.Options(
		plugin.NewFxOptions(),
		builtin.NewFxOptions(),
		fx.Provide(
			newInitializer,
			runtime.NewRunContext,
		),
	)
}
