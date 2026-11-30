package scheduler

import "go.uber.org/fx"

func NewFxOption() fx.Option {
	return fx.Provide(newScheduler)
}
