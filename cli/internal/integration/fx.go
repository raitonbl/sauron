package integration

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/builtin"
	"github.com/raitonbl/sauron/cli/internal/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/integration/service"
)

func NewFxOption() fx.Option {
	return fx.Options(
		builtin.NewFxOption(),
		AsSource(func() coreSource { return coreSource{} }),
		fx.Provide(
			newTypes,
			newHookedCatalog,
			newInitializer,
			runtime.NewRunContext,
		),
	)
}

// newHookedCatalog reads every source once the application starts: the plugins' sentences are known only after
// their launch, which their source's own start hook does first.
func newHookedCatalog(lc fx.Lifecycle, in catalogParams) Catalog {
	c := newCatalog(in)
	lc.Append(fx.StartHook(c.start))
	return c
}

func AsSource(constructor any) fx.Option {
	return fx.Provide(fx.Annotate(constructor, fx.As(new(source)), fx.ResultTags(`group:"sources"`)))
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
