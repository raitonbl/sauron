package execution

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/oklog/ulid/v2"
	"golang.org/x/sync/semaphore"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/service"
)

// run is one Run of the service, never reused: it owns the run's folder, permits and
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
	// permits admit whole suites, each taking as many as its Concurrency; concurrency is
	// their number, N.
	permits     *semaphore.Weighted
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

func newRun(suites suitePlan, plan service.ExecutionPlan, runner suiteRunner, build config.BuildInfo, cfg config.Configuration, mask *config.SecretMask, router telemetryFileRouter) (*run, error) {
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
		withSecretMaskingDecorator(mask))
	concurrency := cfg.Concurrency()
	return &run{
		id:          id,
		name:        plan.Name,
		path:        path,
		plan:        suites,
		features:    features,
		planned:     planned,
		runner:      runner,
		permits:     semaphore.NewWeighted(int64(concurrency)),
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
	r.monitor.Notify(service.RunStarted{
		RunID: r.id, Name: r.name, Path: r.path, At: time.Now(), Features: r.features, Scenarios: r.planned,
	})
	admission, stopAdmitting := r.admit(ctx)
	err := r.runSuites(ctx, admission)
	stopAdmitting()
	r.monitor.Notify(service.RunFinished{Err: err, At: time.Now()})
	return err
}

// admit gives the run's admission, which ends with ctx, or with errDrained as its cause once
// the drain is closed. Its watcher tells the monitor of the drain and of ctx's cancel, each
// once, the drain first when both are seen at once; stopAdmitting ends the admission and
// waits for the watcher, so neither follows RunFinished. A drain closed before the run starts
// ends the admission before admit returns, so no suite is admitted while the watcher has yet
// to see it.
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
		w.monitor.Notify(service.RunDraining{At: time.Now()})
		w.stop(errDrained)
		w.drain = nil
		return true
	default:
	}
	select {
	case <-w.cancelled:
		w.monitor.Notify(service.RunCancelling{At: time.Now()})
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
	dirs := newScenarioDirectories("", planned)
	for i := range planned {
		planned[i].Directory = dirs.relativeOf(planned[i].Scenario)
	}
	return plannedFeatures, planned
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
