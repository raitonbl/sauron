package app

import (
	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// NewRootPool is the pool every execution's scenarios draw their slots from; whoever calls it stops it.
func NewRootPool() pond.Pool {
	return pond.NewPool(config.MaxConcurrency())
}

// WithRootPool makes root the graph's root pool, which the graph then never stops.
func WithRootPool(root pond.Pool) fx.Option {
	// A decorator without parameters replaces the value: the graph's own root is never built.
	return fx.Decorate(fx.Annotate(func() pond.Pool { return root }, fx.ResultTags(`name:"root"`)))
}

func newPool(lc fx.Lifecycle) pond.Pool {
	p := pond.NewPool(config.MaxConcurrency())
	lc.Append(fx.StopHook(p.StopAndWait))
	return p
}

func newRootPool(lc fx.Lifecycle) pond.Pool {
	p := NewRootPool()
	lc.Append(fx.StopHook(p.StopAndWait))
	return p
}
