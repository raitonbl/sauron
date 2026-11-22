package language

import "go.uber.org/fx"

// NewFxOptions provides the Parser.
func NewFxOptions() fx.Option {
	return fx.Provide(NewParser)
}
