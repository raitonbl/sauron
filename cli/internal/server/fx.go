package server

import "go.uber.org/fx"

// NewFxOptions provides the *Server, started and stopped with the application. The graph must hold
// a Mask, a *zap.Logger and every use case rest.UseCases names.
func NewFxOptions() fx.Option {
	return fx.Provide(newServer)
}
