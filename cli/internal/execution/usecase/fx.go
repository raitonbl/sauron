package usecase

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

func NewFxOption() fx.Option {
	return fx.Provide(
		newValidateUseCase,
		newSubscribeEventsUseCase,
		newGetVocabularyUseCase,
		newCreateExecutionUseCase,
		newCancelExecutionUseCase,
		newDeleteExecutionUseCase,
		newListExecutionsUseCase,
		newGetExecutionUseCase,
		newWaitExecutionUseCase,
		newListFeaturesUseCase,
		newListScenariosUseCase,
		newGetScenarioUseCase,
		newReadScenarioLogUseCase,
		newReadScenarioTraceUseCase,
		newListPluginsUseCase,
		newListProjectParametersUseCase,
		newListProjectTypesUseCase,
		newSaveProjectValuesUseCase,
		newListProjectPresetsUseCase,
		newListPresetScenariosUseCase,
		newCreateProjectPresetUseCase,
		newUpdateProjectPresetUseCase,
		newRemoveProjectPresetUseCase,
		func() service.APIEventEncoder { return encodeExecutionChange },
		newRunUseCase,
	)
}
