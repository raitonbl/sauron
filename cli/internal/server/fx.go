package server

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/server/rest"
)

// NewFxOptions provides the *Server, started and stopped with the application. The graph must hold
// a Mask, a *zap.Logger and every use case the API's controllers take.
func NewFxOptions() fx.Option {
	return fx.Options(rest.NewFxOptions(), fx.Provide(newServer))
}
