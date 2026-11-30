package app

import (
	"github.com/alitto/pond/v2"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// Unbounded and never queueing, so a task may wait on another; every other pool is a subpool of it and inherits
// that. A panic crashes the process: recovered in a waiter, it would hang whoever waits for it.
func newAppPondPool() pond.Pool {
	return pond.NewPool(0, pond.WithoutPanicRecovery())
}

type subpoolParams struct {
	fx.In
	AppPondPool pond.Pool `name:"appPondPool"`
}

// Bounds the scenarios running in the process, one per CPU; each run takes its slots from it.
func newScenarioPondPool(in subpoolParams) pond.Pool {
	return in.AppPondPool.NewSubpool(config.MachineConcurrencyLimit())
}

// Bounds the plugins starting at once, one per CPU.
func newPluginPondPool(in subpoolParams) pond.Pool {
	return in.AppPondPool.NewSubpool(config.MachineConcurrencyLimit())
}

// Unbounded: each suite holds its task while its scenarios run, and the scenario pool already bounds the work.
func newSuitePondPool(in subpoolParams) pond.Pool {
	return in.AppPondPool.NewSubpool(0)
}
