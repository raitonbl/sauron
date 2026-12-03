package server

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/console/server/rest"
)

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
