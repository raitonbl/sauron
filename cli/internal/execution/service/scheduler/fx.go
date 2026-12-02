package scheduler

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

func NewFxOption() fx.Option {
	return fx.Provide(newHookedScheduler)
}

// The stop hook is appended here rather than through fx.OnStop, whose hooks all bear one function name: the server
// graph's stop-order test tells the scheduler's stop by its name. It is appended after appPondPool's hook, so it runs
// before the pool waits for the runs, while a cancelled run can still submit to its subpools.
func newHookedScheduler(lc fx.Lifecycle, in schedulerParams) service.ExecutionService {
	s := newScheduler(in)
	lc.Append(fx.StopHook(s.Stop))
	return s
}
