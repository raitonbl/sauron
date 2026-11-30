package scheduler

import (
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/service"
)

func NewFxOption() fx.Option {
	return fx.Provide(newHookedScheduler)
}

// newHookedScheduler appends the scheduler's stop hook itself rather than through fx.OnStop, whose hooks all bear
// one function name: the server graph's stop-order test tells the scheduler's stop by its name. The hook is a
// backstop for every path whose Stop did not see the runs end. It is appended after appPondPool's hook (the
// scheduler takes appPondPool), so it runs before the pool waits for the runs, while a cancelled run can still
// submit to its subpools.
func newHookedScheduler(lc fx.Lifecycle, in schedulerParams) service.ExecutionService {
	s := newScheduler(in)
	lc.Append(fx.StopHook(s.Stop))
	return s
}
