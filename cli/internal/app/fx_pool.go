package app

import (
	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// newAppPondPool is the process's one pool, unbounded: every other pool is a subpool of it. It never queues, so a
// task may wait on another, and it leaves a panic to crash the process as a plain goroutine's would: a recovered
// panic in a waiter would hang whoever waits for it. Its subpools inherit that.
func newAppPondPool() pond.Pool {
	return pond.NewPool(0, pond.WithoutPanicRecovery())
}

type subpoolParams struct {
	fx.In
	AppPondPool pond.Pool `name:"appPondPool"`
}

// newScenarioPondPool bounds the scenarios running in the process, one per CPU; each run takes its slots from it.
func newScenarioPondPool(in subpoolParams) pond.Pool {
	return in.AppPondPool.NewSubpool(config.MaxConcurrency())
}

// newPluginPondPool bounds the plugins starting at once, one per CPU.
func newPluginPondPool(in subpoolParams) pond.Pool {
	return in.AppPondPool.NewSubpool(config.MaxConcurrency())
}

// newSuitePondPool runs the suites, each holding its task while its scenarios run; unbounded for now, since the
// scenarios pool already bounds the work.
func newSuitePondPool(in subpoolParams) pond.Pool {
	return in.AppPondPool.NewSubpool(0)
}
