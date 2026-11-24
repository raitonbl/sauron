package service

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"time"

	"github.com/delfimarime/sauron/cli/internal/integration"
)

var errNoSteps = errors.New("executor: scenario has no steps")

type executor interface {
	Execute(ctx context.Context, s suite) (*report, error)
}

// suite is one godog suite: the ungrouped scenarios of the run, or one group's.
type suite struct {
	// Features are the suite's feature files, in path order, each holding only the
	// suite's pickles; Tags makes godog keep the same ones.
	Features    []Feature
	Tags        string
	Concurrency int
	Slot        slotRule
	Root        string
	Logs        scenarioLogs
	// Timeout bounds each scenario: its ctx has that deadline from the start of the
	// scenario until its AfterScenario hooks, which run without it so that a scenario
	// that ran out of time still cleans up. Zero means no deadline.
	Timeout time.Duration
}

// scenarioLogs is shared by the suites running in parallel, so Open is called from several goroutines.
type scenarioLogs interface {
	Open(scenario Scenario) (io.WriteCloser, error)
}

type report struct {
	Scenarios []ScenarioResult
}

// slots bounds the scenarios of a run running at once. Its waiters are served first come,
// first served.
type slots interface {
	AcquirePermit(ctx context.Context) error
	ReleasePermit()
}

// slotRule is how a suite's scenarios hold the run's slots.
type slotRule interface {
	// hold blocks until the suite has what it holds for its whole run, or ctx ends.
	hold(ctx context.Context) (release func(), err error)
	scenario() scenarioDecorator
}

// groupSlot holds one slot from before the group's first scenario until after its last,
// so no other scenario takes it in between.
type groupSlot struct{ slots slots }

func (g groupSlot) hold(ctx context.Context) (func(), error) {
	if err := g.slots.AcquirePermit(ctx); err != nil {
		return nil, err
	}
	return g.slots.ReleasePermit, nil
}

func (groupSlot) scenario() scenarioDecorator {
	return func(next integration.Initializer) integration.Initializer { return next }
}

// scenarioSlot has each scenario hold a slot of its own while it runs. It counts the ones
// held, so the suite gives back any whose scenario never reached its last After hook: godog
// does not recover a panic of a hook that ran before it.
type scenarioSlot struct {
	slots slots
	held  atomic.Int64
}

func newScenarioSlot(s slots) *scenarioSlot { return &scenarioSlot{slots: s} }

func (s *scenarioSlot) AcquirePermit(ctx context.Context) error {
	if err := s.slots.AcquirePermit(ctx); err != nil {
		return err
	}
	s.held.Add(1)
	return nil
}

func (s *scenarioSlot) ReleasePermit() {
	s.held.Add(-1)
	s.slots.ReleasePermit()
}

func (s *scenarioSlot) hold(context.Context) (func(), error) {
	return s.releaseHeld, nil
}

func (s *scenarioSlot) releaseHeld() {
	for n := s.held.Load(); n > 0; n = s.held.Load() {
		if s.held.CompareAndSwap(n, n-1) {
			s.slots.ReleasePermit()
		}
	}
}

func (s *scenarioSlot) scenario() scenarioDecorator {
	return slot(s)
}
