package usecase

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// NewFxOption provides every use case and the API event encoder; fx builds only those a graph asks for, with their dependencies.
func NewFxOption() fx.Option {
	return fx.Provide(
		newValidateUseCase,
		newGetVocabularyUseCase,
		newCreateExecutionUseCase,
		newCancelExecutionUseCase,
		newDeleteExecutionUseCase,
		newListExecutionsUseCase,
		newGetExecutionUseCase,
		newListFeaturesUseCase,
		newListScenariosUseCase,
		newGetScenarioUseCase,
		newSubscribeEventsUseCase,
		newReadScenarioLogUseCase,
		newReadScenarioTraceUseCase,
		newGetInfoUseCase,
		newGetConfigurationUseCase,
		newListPluginsUseCase,
		func() service.EventEncoder { return encodeExecutionChange },
		newRunUseCase,
	)
}
