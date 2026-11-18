package executor

import "go.uber.org/fx"

// NewFxOptions provides the Executor.
func NewFxOptions() fx.Option {
	return fx.Provide(New)
}
