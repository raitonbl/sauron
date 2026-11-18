package orchestrator

import "go.uber.org/fx"

// NewFxOptions provides the Orchestrator and the Discovery it finds units with.
func NewFxOptions() fx.Option {
	return fx.Provide(New, NewDiscovery)
}
