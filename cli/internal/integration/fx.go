package integration

import (
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// NewFxOptions provides the runtime.Types of the configuration, the Catalog of every
// Source added with AsSource, Sauron's own included, and the Initializer that binds
// it in each scenario. The plugins' Source comes from plugin.NewFxOptions, which a
// graph adds beside it.
func NewFxOptions() fx.Option {
	return fx.Options(
		builtin.NewFxOptions(),
		AsSource(func() coreSource { return coreSource{} }),
		fx.Provide(
			newTypes,
			newCatalog,
			newInitializer,
			runtime.NewRunContext,
		),
	)
}

// newTypes are the built-in placeholder types, a {status} taking only service.Statuses,
// and the configuration's custom types.
func newTypes(cfg config.Configuration) (runtime.Types, error) {
	statuses := make([]any, len(service.Statuses))
	for i, s := range service.Statuses {
		statuses[i] = string(s)
	}
	return runtime.NewTypes(
		cfg.Types, runtime.WithCheck("status", checkStatus, map[string]any{"enum": statuses}),
	)
}

func checkStatus(v any) error {
	s, _ := v.(string)
	_, err := service.ParseStatus(s)
	return err //nolint:wrapcheck // the binder names the value
}
