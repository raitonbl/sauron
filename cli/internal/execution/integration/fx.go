package integration

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func NewFxOption() fx.Option {
	return fx.Options(
		builtin.NewFxOption(),
		AsSentenceSource(func() coreSource { return coreSource{} }),
		fx.Provide(
			newParameterTypes,
			newHookedSentenceCatalog,
			newScenarioInitializer,
			runtime.NewRunContext,
		),
	)
}

// Reads every source once the application starts: the plugins' sentences are known only after
// their launch, which their source's own start hook does first.
func newHookedSentenceCatalog(lc fx.Lifecycle, in sentenceCatalogParams) SentenceCatalog {
	c := newSentenceCatalog(in)
	lc.Append(fx.StartHook(c.start))
	return c
}

func AsSentenceSource(constructor any) fx.Option {
	return fx.Provide(fx.Annotate(constructor, fx.As(new(sentenceSource)), fx.ResultTags(`group:"sources"`)))
}

func newParameterTypes(cfg config.Configuration) (runtime.ParameterTypes, error) {
	statuses := make([]any, 0, len(service.Statuses))
	for _, s := range enumOf(service.Statuses) {
		statuses = append(statuses, s)
	}
	return runtime.NewParameterTypes(
		cfg.Types, runtime.WithCheck("status", checkStatus, map[string]any{"enum": statuses}),
	)
}

func checkStatus(v any) error {
	s, _ := v.(string)
	_, err := service.ParseStatus(s)
	return err
}
