package web

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/web/rest"
)

// NewFxOption provides the *Server, started and stopped with the application. The graph must hold
// a Mask, a *zap.Logger and every use case the API's controllers take.
func NewFxOption() fx.Option {
	return fx.Options(
		rest.NewFxOption(),
		fx.Provide(newHookedServer),
	)
}

func newHookedServer(lc fx.Lifecycle, in serverParams) *Server {
	s := newServer(in)
	lc.Append(fx.Hook{OnStart: s.start, OnStop: s.stop})
	return s
}
