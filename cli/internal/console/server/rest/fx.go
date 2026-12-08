package rest

import "go.uber.org/fx"

func NewFxOption() fx.Option {
	return fx.Provide(
		asController(newInfoController),
		asController(newConfigurationController),
		asController(newPluginController),
		asController(newProjectController),
		asController(newPresetController),
		asController(newRepositoryController),
		asController(newVocabularyController),
		asController(newValidationController),
		asController(newExecutionController),
		asController(newFeatureController),
		asController(newScenarioController),
		asController(newEventController),
		newAPI,
	)
}

func asController(constructor any) any {
	return fx.Annotate(constructor, fx.As(new(controller)), fx.ResultTags(`group:"controllers"`))
}
