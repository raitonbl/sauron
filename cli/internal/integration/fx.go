package integration

import (
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/integration/builtin"
	"github.com/delfimarime/hecate/cli/internal/integration/plugin"
)

// NewFxOptions provides the Initializer that binds every scenario to the providers.
func NewFxOptions() fx.Option {
	return fx.Options(
		plugin.NewFxOptions(),
		builtin.NewFxOptions(),
		fx.Provide(newInitializer),
	)
}
