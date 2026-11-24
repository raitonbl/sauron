package app

import (
	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func newPool(lc fx.Lifecycle, cfg config.Configuration) pond.Pool {
	p := pond.NewPool(cfg.Concurrency())
	lc.Append(fx.StopHook(p.StopAndWait))
	return p
}
