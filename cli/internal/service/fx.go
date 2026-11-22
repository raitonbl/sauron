package service

import "go.uber.org/fx"

func NewFxOptions() fx.Option {
	return fx.Provide(
		NewParser,
		newExecutor,
		newExecutionService,
		newDiscoveryService,
	)
}
