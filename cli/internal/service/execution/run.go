package execution

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/failsafe-go/failsafe-go/bulkhead"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
)

// run is one Run of the service, never reused: it owns the run's folder, permits and
// monitor, and the suites' results.
type run struct {
	id     string
	plan   suitePlan
	runner suiteRunner
	limit  concurrencyLimit
	// concurrency is the limit's size, which the ungrouped suite runs godog at.
	concurrency int
	// dir holds a folder per feature file of each suite, which holds a folder per
	// scenario: the files the scenarios share with their plugins.
	dir     string
	base    suite
	monitor service.Monitor
	results *scenarioResultCollector
	drain   <-chan struct{}
}

func newRun(suites suitePlan, plan service.ExecutionPlan, runner suiteRunner, cfg config.Configuration) (*run, error) {
	dir, err := os.MkdirTemp("", "sauron-*")
	if err != nil {
		return nil, fmt.Errorf("execution: run dir: %w", err)
	}
	results := newScenarioResultCollector(suites.Features)
	monitor := decorateMonitor(broadcastMonitor(results, plan.Monitor),
		withSerializedDeliveryDecorator,
		withSecretMaskingDecorator(config.NewSecretMask(cfg)))
	concurrency := cfg.Concurrency()
	return &run{
		id:          rand.Text(),
		plan:        suites,
		runner:      runner,
		limit:       bulkhead.New[any](uint(concurrency)),
		concurrency: concurrency,
		dir:         dir,
		base: suite{
			Root:    dir,
			Logs:    logsOf(plan, suites.Features),
			Monitor: monitor,
			Timeout: cfg.Execution.ScenarioTimeout,
		},
		monitor: monitor,
		results: results,
		drain:   plan.Drain,
	}, nil
}

func logsOf(plan service.ExecutionPlan, features []service.Feature) scenarioLogs {
	if plan.LogDir == "" {
		return discardLogs{}
	}
	return newDirectoryLogs(plan.LogDir, features)
}

// start tells the monitor of the run's start and end, around its suites.
func (r *run) start(ctx context.Context) error {
	r.monitor.Notify(service.RunStarted{RunID: r.id, At: time.Now(), Scenarios: r.planned()})
	admission, stopAdmitting := r.admit(ctx)
	err := r.runSuites(ctx, admission)
	stopAdmitting()
	r.monitor.Notify(service.RunFinished{Err: err, At: time.Now()})
	return err
}

// admit gives the run's admission, which ends with ctx, or with errDrained as its cause once
// the drain is closed. Its watcher tells the monitor of the drain; stopAdmitting ends the
// admission and waits for the watcher, so RunDraining never follows RunFinished.
func (r *run) admit(ctx context.Context) (admission context.Context, stopAdmitting func()) {
	admission, stop := context.WithCancelCause(ctx)
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		select {
		case <-r.drain: // a nil drain blocks forever: the run never drains
			r.monitor.Notify(service.RunDraining{At: time.Now()})
			stop(errDrained)
		case <-admission.Done():
		}
	}()
	return admission, func() {
		stop(nil)
		<-watched
	}
}

// planned is every scenario of the run, by feature file, in the order written.
func (r *run) planned() []service.PlannedScenario {
	var planned []service.PlannedScenario
	for _, f := range r.plan.Features {
		for _, p := range f.Pickles {
			planned = append(planned, service.PlannedScenario{Scenario: service.Scenario{Source: f.Source, Pickle: p}, Group: f.GroupOf(p), Steps: len(p.Steps)})
		}
	}
	return planned
}

// runSuites runs every suite at once, each a task of a pool of their number, so a suite
// waits only for the run's permits, never for a worker. The pool is not stopped: once the
// group is done its queue is empty, and its workers exit. The group does not take ctx: a
// suite that has not started when ctx or the admission ends still runs, and records its
// scenarios as skipped.
func (r *run) runSuites(ctx, admission context.Context) error {
	suites := r.suites(admission)
	wg := pond.NewPool(len(suites)).NewGroup()
	for _, s := range suites {
		wg.SubmitErr(func() error { return r.runner.Run(ctx, s) })
	}
	if err := wg.Wait(); err != nil {
		return fmt.Errorf("execution: %w", err)
	}
	return nil
}

func (r *run) suites(admission context.Context) []suite {
	base := r.base
	base.Admission = admission
	suites := make([]suite, 0, len(r.plan.Groups)+1)
	if r.plan.Ungrouped != nil {
		suites = append(suites, base.of(*r.plan.Ungrouped, r.concurrency, newPermitPerScenario(r.limit)))
	}
	for _, group := range r.plan.Groups {
		suites = append(suites, base.of(group, 1, permitPerGroup{r.limit}))
	}
	return suites
}

// result is what ran, also after a failed start.
func (r *run) result() *service.ExecutionResult {
	return r.results.result()
}

func (r *run) close() error {
	if err := os.RemoveAll(r.dir); err != nil {
		return fmt.Errorf("execution: remove run dir: %w", err)
	}
	return nil
}
