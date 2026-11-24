package app

import (
	"runtime"

	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

func newPool(lc fx.Lifecycle, cfg config.Configuration) pond.Pool {
	concurrency := cfg.Execution.Concurrency

	if concurrency <= 0 {
		concurrency = runtime.GOMAXPROCS(0)
	}
	if engine, ok := cfg.Engine(); ok && engine.Concurrency != nil {
		concurrency = min(concurrency, *engine.Concurrency)
	}

	p := pond.NewPool(concurrency)
	lc.Append(fx.StopHook(p.StopAndWait))
	return p
}
