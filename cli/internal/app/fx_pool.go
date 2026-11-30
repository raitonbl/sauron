package app

import (
	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// newGlobalPool is the process's one pool, unbounded: every other pool is a subpool of it, and its stop waits for
// every task of the tree. It is built before its subpools, so it stops after everything that submits to them.
// It never queues, so a task may wait on another, and it leaves a panic to crash the process as a plain
// goroutine's would: a recovered panic in a waiter would hang whoever waits for it. Its subpools inherit that.
func newGlobalPool(lc fx.Lifecycle) pond.Pool {
	p := pond.NewPool(0, pond.WithoutPanicRecovery())
	lc.Append(fx.StopHook(p.StopAndWait))
	return p
}

type subpoolParams struct {
	fx.In
	Global pond.Pool `name:"global"`
}

// newScenariosPool bounds the scenarios running in the process, one per CPU; each run takes its slots from it.
func newScenariosPool(in subpoolParams) pond.Pool {
	return in.Global.NewSubpool(config.MaxConcurrency())
}

// newPluginsPool bounds the plugins starting at once, one per CPU.
func newPluginsPool(in subpoolParams) pond.Pool {
	return in.Global.NewSubpool(config.MaxConcurrency())
}

// newSuitesPool runs the suites, each holding its task while its scenarios run; unbounded for now, since the
// scenarios pool already bounds the work.
func newSuitesPool(in subpoolParams) pond.Pool {
	return in.Global.NewSubpool(0)
}
