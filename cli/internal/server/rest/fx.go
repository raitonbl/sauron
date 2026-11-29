package rest

import "go.uber.org/fx"

// NewFxOptions provides the *API; the graph must provide every use case the controllers take.
func NewFxOptions() fx.Option {
	return fx.Provide(
		asController(newInfoController),
		asController(newConfigurationController),
		asController(newPluginController),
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
