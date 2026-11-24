package execution

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/failsafe-go/failsafe-go/bulkhead"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
)

// run is one Run of the service, never reused: it owns the run's folder, permits and
// monitor, the suites' results and the report.
type run struct {
	id   string
	plan suitePlan
	// planned is every scenario of the plan, in the order written.
	planned []service.PlannedScenario
	runner  suiteRunner
	limit   concurrencyLimit
	// concurrency is the limit's size, which the ungrouped suite runs godog at.
	concurrency int
	// dir holds a folder per feature file of each suite, which holds a folder per
	// scenario: the files the scenarios share with their plugins.
	dir     string
	monitor service.Monitor
	// timeout bounds each scenario; zero means no deadline.
	timeout time.Duration
	results *scenarioResultCollector
	// report is nil when the plan asks for none.
	report *reportDirectoryWriter
	drain  <-chan struct{}
}

func newRun(suites suitePlan, plan service.ExecutionPlan, runner suiteRunner, build config.BuildInfo, cfg config.Configuration, router telemetryFileRouter) (*run, error) {
	planned := plannedOf(suites.Features)
	results := newScenarioResultCollector(planned)
	monitors := []service.Monitor{results, plan.Monitor}
	var report *reportDirectoryWriter
	if plan.ReportDir != "" {
		var err error
		if report, err = newReportDirectoryWriter(plan.ReportDir, planned, build, cfg, router); err != nil {
			return nil, err
		}
		monitors = append(monitors, report)
	}
	dir, err := os.MkdirTemp("", "sauron-*")
	if err != nil {
		return nil, fmt.Errorf("execution: run dir: %w", err)
	}
	monitor := decorateMonitor(broadcastMonitor(monitors...),
		withSerializedDeliveryDecorator,
		withSecretMaskingDecorator(config.NewSecretMask(cfg)))
	concurrency := cfg.Concurrency()
	return &run{
		id:          rand.Text(),
		plan:        suites,
		planned:     planned,
		runner:      runner,
		limit:       bulkhead.New[any](uint(concurrency)),
		concurrency: concurrency,
		dir:         dir,
		monitor:     monitor,
		timeout:     cfg.Execution.ScenarioTimeout,
		results:     results,
		report:      report,
		drain:       plan.Drain,
	}, nil
}

// start tells the monitor of the run's start and end, around its suites.
func (r *run) start(ctx context.Context) error {
	r.monitor.Notify(service.RunStarted{RunID: r.id, At: time.Now(), Scenarios: r.planned})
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

// plannedOf is every scenario of features, by feature file, in the order written.
func plannedOf(features []service.Feature) []service.PlannedScenario {
	var planned []service.PlannedScenario
	for _, f := range features {
		for _, p := range f.Pickles {
			keywords := make([]string, 0, len(p.Steps))
			for _, step := range p.Steps {
				keywords = append(keywords, f.KeywordOf(step))
			}
			planned = append(planned, service.PlannedScenario{
				Scenario: service.Scenario{Source: f.Source, Pickle: p}, Group: f.GroupOf(p), Keywords: keywords,
			})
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
	build := func(spec suiteSpec, concurrency int, permits permitPolicy) suite {
		return suite{
			Features: spec.Features, Tags: spec.Tags, Concurrency: concurrency, Permits: permits,
			Admission: admission, Root: r.dir, Monitor: r.monitor, Timeout: r.timeout,
		}
	}
	suites := make([]suite, 0, len(r.plan.Groups)+1)
	if r.plan.Ungrouped != nil {
		suites = append(suites, build(*r.plan.Ungrouped, r.concurrency, newPermitPerScenario(r.limit)))
	}
	for _, group := range r.plan.Groups {
		suites = append(suites, build(group, 1, permitPerGroup{r.limit}))
	}
	return suites
}

// close gives the report's first error, and removes the run's folder.
func (r *run) close() error {
	var errs []error
	if r.report != nil {
		errs = append(errs, r.report.Close())
	}
	if err := os.RemoveAll(r.dir); err != nil {
		errs = append(errs, fmt.Errorf("execution: remove run dir: %w", err))
	}
	return errors.Join(errs...)
}
