package execution

import "go.uber.org/fx"

func NewFxOptions() fx.Option {
	return fx.Provide(newSuiteRunner, newExecutionService)
}
