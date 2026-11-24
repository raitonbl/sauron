package integration

import (
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/builtin"
	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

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

func newTypes(cfg config.Configuration) (runtime.Types, error) {
	statuses := make([]any, 0, len(service.Statuses))
	for _, s := range enumOf(service.Statuses) {
		statuses = append(statuses, s)
	}
	return runtime.NewTypes(
		cfg.Types, runtime.WithCheck("status", checkStatus, map[string]any{"enum": statuses}),
	)
}

func checkStatus(v any) error {
	s, _ := v.(string)
	_, err := service.ParseStatus(s)
	return err
}
