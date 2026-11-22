package integration

import (
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/integration/builtin"
	"github.com/delfimarime/hecate/cli/internal/integration/dynamic"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
)

func NewFxOptions() fx.Option {
	return fx.Options(
		plugin.NewFxOptions(),
		builtin.NewFxOptions(),
		fx.Provide(
			newInitializer,
			dynamic.NewRunContext,
		),
	)
}
