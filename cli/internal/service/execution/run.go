package execution

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/oklog/ulid/v2"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/execution/report"
)

// run is one Run of the service, never reused: it owns the run's folder, slots and
// monitor, the suites' results and the report.
type run struct {
	id   string
	name string
	// path is the plan's path, absolute.
	path string
	plan suitePlan
	// features and planned are every feature and scenario of the plan, in the order written.
	features []service.PlannedFeature
	planned  []service.PlannedScenario
	runner   suiteRunner
	// slots is the run's subpool of the root: a scenario runs only while it holds one of its
	// workers. It is not stopped, since pond stops a pool on a goroutine of its process-wide
	// pool; close ends its context instead, which drops it from the root context's children.
	// Every slot is back by then, and an abandoned queued task returns as soon as a worker
	// reaches it.
	slots     pond.Pool
	stopSlots context.CancelFunc
	// dir holds a folder per feature file of each suite, which holds a folder per
	// scenario: the files the scenarios share with their plugins.
	dir     string
	monitor service.Monitor
	// timeout bounds each scenario; zero means no deadline.
	timeout time.Duration
	results *scenarioResultCollector
	// report is nil when the plan asks for none.
	report *report.Writer
	drain  <-chan struct{}
}

func newRun(suites suitePlan, plan service.ExecutionPlan, runner suiteRunner, build config.BuildInfo, cfg config.Configuration, mask *config.SecretMask, files report.TelemetryFiles, root pond.Pool) (*run, error) {
	// A subpool of 0 would be the root's whole size, and one above it panics: the root was
	// sized when the process started, and GOMAXPROCS may have grown since.
	size := max(cfg.Concurrency, 1)
	if size > root.MaxConcurrency() {
		return nil, fmt.Errorf("%w: concurrency %d: at most %d", config.ErrInvalid, size, root.MaxConcurrency())
	}
	features, planned := plannedOf(suites.Features)
	path, err := filepath.Abs(plan.Path)
	if err != nil {
		return nil, fmt.Errorf("execution: plan path: %w", err)
	}
	id := plan.ID
	if id == "" {
		id = ulid.Make().String()
	}
	results := newScenarioResultCollector(planned)
	monitors := []service.Monitor{results, plan.Monitor}
	var writer *report.Writer
	if plan.ReportDir != "" {
		var err error
		if writer, err = report.NewWriter(plan.ReportDir, planned, plan.Plugins, build, cfg, files); err != nil {
			return nil, err
		}
		monitors = append(monitors, writer)
	}
	dir, err := os.MkdirTemp("", "sauron-*")
	if err != nil {
		return nil, fmt.Errorf("execution: run dir: %w", err)
	}
	slotsCtx, stopSlots := context.WithCancel(root.Context())
	monitor := decorateMonitor(broadcastMonitor(monitors...),
		withSerializedDeliveryDecorator,
		withSecretMaskingDecorator(mask))
	return &run{
		id:        id,
		name:      plan.Name,
		path:      path,
		plan:      suites,
		features:  features,
		planned:   planned,
		runner:    runner,
		slots:     root.NewSubpool(size, pond.WithContext(slotsCtx)),
		stopSlots: stopSlots,
		dir:       dir,
		monitor:   monitor,
		timeout:   cfg.Execution.ScenarioTimeout,
		results:   results,
		report:    writer,
		drain:     plan.Drain,
	}, nil
}

// start tells the monitor of the run's start and end, around its suites.
func (r *run) start(ctx context.Context) error {
	r.monitor.Notify(service.RunStartedEvent{
		RunID: r.id, Name: r.name, Path: r.path, At: time.Now(), Features: r.features, Scenarios: r.planned,
	})
	admission, stopAdmitting := r.admit(ctx)
	err := r.runSuites(ctx, admission)
	stopAdmitting()
	r.monitor.Notify(service.RunFinishedEvent{Err: err, At: time.Now()})
	return err
}

// suites builds the run's suites: the groups by name, at 1 each, then the ungrouped suite at the
// run's concurrency, all drawing their scenarios' slots from the run's subpool.
func (r *run) suites(admission context.Context) []suite {
	build := func(spec suiteSpec, concurrency int) suite {
		return suite{
			Features: spec.Features, Tags: spec.Tags, Concurrency: concurrency, Slots: r.slots,
			Admission: admission, Root: r.dir, Monitor: r.monitor, Timeout: r.timeout,
		}
	}
	suites := make([]suite, 0, len(r.plan.Groups)+1)
	for _, group := range r.plan.Groups {
		suites = append(suites, build(group, 1))
	}
	if r.plan.Ungrouped != nil {
		suites = append(suites, build(*r.plan.Ungrouped, r.slots.MaxConcurrency()))
	}
	return suites
}

// runSuites starts every suite at once, each a task of a pool of their number, since a suite
// keeps its goroutine for as long as its scenarios run. Each suite is a task of its own, not of
// a pond group, which would start no task once one failed. The pool is not stopped: once every
// task is done its queue is empty, and its workers exit.
func (r *run) runSuites(ctx, admission context.Context) error {
	suites := r.suites(admission)
	pool := pond.NewPool(len(suites))
	tasks := make([]pond.Task, 0, len(suites))
	for _, s := range suites {
		tasks = append(tasks, pool.SubmitErr(func() error { return r.runner.Run(ctx, s) }))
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

// admit gives the run's admission, which ends with ctx, or with errDrained as its cause once
// the drain is closed. Its watcher tells the monitor of the drain and of ctx's cancel, each
// once, the drain first when both are seen at once; stopAdmitting ends the admission and
// waits for the watcher, so neither follows RunFinishedEvent. A drain closed before the run starts
// ends the admission before admit returns, so no scenario takes a slot while the watcher has
// yet to see it.
func (r *run) admit(ctx context.Context) (admission context.Context, stopAdmitting func()) {
	admission, stop := context.WithCancelCause(ctx)
	w := &runWatcher{monitor: r.monitor, drain: r.drain, cancelled: ctx.Done(), stop: stop}
	select {
	case <-w.drain:
		w.announce()
	default:
	}
	stopped, watched := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watched)
		w.watch(stopped)
	}()
	return admission, func() {
		stop(nil)
		close(stopped)
		<-watched
	}
}

// runWatcher tells the monitor of a run's drain and cancel. A channel it has announced is
// set to nil, which never fires.
type runWatcher struct {
	monitor          service.Monitor
	drain, cancelled <-chan struct{}
	// stop ends the run's admission.
	stop context.CancelCauseFunc
}

// watch announces what fires until stopped, and what has fired by then.
func (w *runWatcher) watch(stopped <-chan struct{}) {
	for {
		select {
		case <-w.drain:
		case <-w.cancelled:
		case <-stopped:
			for w.announce() {
			}
			return
		}
		for w.announce() {
		}
	}
}

// announce tells of one closed channel, the drain first, and says whether it did.
func (w *runWatcher) announce() bool {
	select {
	case <-w.drain:
		w.monitor.Notify(service.RunDrainingEvent{At: time.Now()})
		w.stop(errDrained)
		w.drain = nil
		return true
	default:
	}
	select {
	case <-w.cancelled:
		w.monitor.Notify(service.RunCancellingEvent{At: time.Now()})
		w.cancelled = nil
		return true
	default:
	}
	return false
}

// plannedOf is every feature of features and their scenarios, by feature file, in the order
// written.
func plannedOf(features []service.Feature) ([]service.PlannedFeature, []service.PlannedScenario) {
	plannedFeatures := make([]service.PlannedFeature, 0, len(features))
	var planned []service.PlannedScenario
	for _, f := range features {
		plannedFeatures = append(plannedFeatures, service.PlannedFeature{ID: f.ID, Name: f.Name, Description: f.Description, Source: f.Source})
		for _, p := range f.Pickles {
			keywords := make([]string, 0, len(p.Steps))
			lines := make([]int64, 0, len(p.Steps))
			for _, step := range p.Steps {
				keywords = append(keywords, f.KeywordOf(step))
				lines = append(lines, f.LineOf(step))
			}
			planned = append(planned, service.PlannedScenario{
				Scenario: service.Scenario{Source: f.Source, Pickle: p}, FeatureID: f.ID, Group: f.GroupOf(p), Keywords: keywords, Lines: lines,
			})
		}
	}
	// the report writer's folders are made by the same function, so they are these.
	dirs := report.NewDirectories("", planned)
	for i := range planned {
		planned[i].Directory = dirs.RelativeOf(planned[i].Scenario)
	}
	return plannedFeatures, planned
}

// close ends the slots' context, gives the report's first error, and removes the run's folder.
func (r *run) close() error {
	r.stopSlots()
	var errs []error
	if r.report != nil {
		errs = append(errs, r.report.Close())
	}
	if err := os.RemoveAll(r.dir); err != nil {
		errs = append(errs, fmt.Errorf("execution: remove run dir: %w", err))
	}
	return errors.Join(errs...)
}
