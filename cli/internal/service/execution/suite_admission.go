package execution

import (
	"context"
	"fmt"
	"time"

	"github.com/alitto/pond/v2"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// suites builds the run's suites in the order they are admitted: the groups by name, at 1
// each, then the ungrouped suite, which leaves a permit to each group but keeps one. A suite
// holds as many permits as its Concurrency.
func (r *run) suites(admission context.Context) []suite {
	build := func(spec suiteSpec, concurrency int) suite {
		return suite{
			Features: spec.Features, Tags: spec.Tags, Concurrency: concurrency,
			Admission: admission, Root: r.dir, Monitor: r.monitor, Timeout: r.timeout,
		}
	}
	suites := make([]suite, 0, len(r.plan.Groups)+1)
	for _, group := range r.plan.Groups {
		suites = append(suites, build(group, 1))
	}
	if r.plan.Ungrouped != nil {
		suites = append(suites, build(*r.plan.Ungrouped, max(r.concurrency-len(r.plan.Groups), 1)))
	}
	return suites
}

// runSuites admits the suites one after another, and runs each admitted suite as a task of a
// pool of their number, so a suite waits only for its permits, never for a worker. Each suite
// is a task of its own, not of a pond group, which would start no task once one failed. The
// pool is not stopped: once every task is done its queue is empty, and its workers exit. Once
// the admission ends, the suite waiting and those behind it are skipped without the runner.
func (r *run) runSuites(ctx, admission context.Context) error {
	suites := r.suites(admission)
	pool := pond.NewPool(len(suites))
	tasks := make([]pond.Task, 0, len(suites))
	announced := false
	for i, s := range suites {
		announce := func() {
			if !announced {
				r.notifyWaiting(suites[i:])
				announced = true
			}
		}
		if !r.admitSuite(admission, s, announce) {
			r.notifyNeverAdmitted(context.Cause(admission), suites[i:])
			break
		}
		tasks = append(tasks, pool.SubmitErr(func() error {
			defer r.permits.Release(int64(s.Concurrency))
			return r.runner.Run(ctx, s)
		}))
	}
	var first error
	for _, task := range tasks {
		if err := task.Wait(); err != nil && first == nil {
			first = err
		}
	}
	if first != nil {
		return fmt.Errorf("execution: %w", first)
	}
	return nil
}

// admitSuite takes s's permits, all at once, calling announce first when they are not free,
// and says whether it took them. Once the admission has ended it takes none, even free ones.
func (r *run) admitSuite(admission context.Context, s suite, announce func()) bool {
	if admission.Err() != nil {
		return false
	}
	n := int64(s.Concurrency)
	if r.permits.TryAcquire(n) {
		return true
	}
	announce()
	return r.permits.Acquire(admission, n) == nil
}

// notifyWaiting sends ScenarioWaiting for each scenario of queued, the first suite that waits
// for its permits and those behind it.
func (r *run) notifyWaiting(queued []suite) {
	for _, scenario := range scenariosOf(queued) {
		r.monitor.Notify(service.ScenarioWaiting{Scenario: scenario, At: time.Now()})
	}
}

// notifyNeverAdmitted finishes each scenario of neverAdmitted skipped, as godog would have had
// it reached them after the admission ended for cause.
func (r *run) notifyNeverAdmitted(cause error, neverAdmitted []suite) {
	for _, scenario := range scenariosOf(neverAdmitted) {
		result := classifyOutcome(skipped(cause), "", false, false)
		result.Scenario = scenario
		r.monitor.Notify(service.ScenarioFinished{Result: result, At: time.Now()})
	}
}

// scenariosOf is every scenario of suites, stepless ones included.
func scenariosOf(suites []suite) []service.Scenario {
	var scenarios []service.Scenario
	for _, s := range suites {
		for _, f := range s.Features {
			for _, p := range f.Pickles {
				scenarios = append(scenarios, service.Scenario{Source: f.Source, Pickle: p})
			}
		}
	}
	return scenarios
}
