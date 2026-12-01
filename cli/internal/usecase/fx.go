package usecase

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/service"
)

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
		newListCollectionsUseCase,
		newListCollectionParametersUseCase,
		newReadCollectionFileUseCase,
		func() service.APIEventEncoder { return encodeExecutionChange },
		newRunUseCase,
	)
}
