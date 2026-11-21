package plugin

import (
	"go.uber.org/fx"
)

func NewFxOptions() fx.Option {
	return fx.Options(
		fx.Provide(
			newHCLogger,
			newGrpcRegistry,
		),
	)
}
