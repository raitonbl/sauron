package integration

import (
	"github.com/delfimarime/hecate/cli/internal/integration/builtin"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
	"go.uber.org/fx"
)

func NewFxOptions() fx.Option {
	return fx.Options(
		fx.Provide(
			plugin.NewFxOptions(),
			builtin.NewFxOptions(),
			newPluginRegistry,
		),
	)
}
