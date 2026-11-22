package app

import (
	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

// newPool is the application's worker pool: whatever runs in parallel runs on it, at
// most execution.concurrency tasks at once (1 below 1). It stops with the application,
// once its running tasks have finished.
func newPool(lc fx.Lifecycle, cfg config.Configuration) pond.Pool {
	p := pond.NewPool(max(1, cfg.Execution.Concurrency))
	lc.Append(fx.StopHook(p.StopAndWait))
	return p
}
