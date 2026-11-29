package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/alitto/pond/v2"
	"github.com/oklog/ulid/v2"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/internal/service/runner/report"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// run is one Run of the service, never reused: it owns the run's folder, slots and
// publish, the suites' results and the report.
type run struct {
	id   string
	name string
	// path is the plan's path, absolute.
	path      string
	suitePlan suitePlan
	// features and planned are every feature and scenario of the plan, in the order written.
	features []service.PlannedFeature
	planned  []service.PlannedScenario
	runner   suiteRunner
	// slots is the run's subpool of the scenarios pool: a scenario runs only while it holds one of its
	// workers. It is not stopped, since pond stops a pool on a goroutine of its process-wide
	// pool; close ends its context instead, which drops it from the scenarios pool context's children.
	// Every slot is back by then, and an abandoned queued task returns as soon as a worker
	// reaches it.
	slots     pond.Pool
	suitePool pond.Pool
	stopSlots context.CancelFunc
	// dir holds a folder per feature file of each suite, which holds a folder per
	// scenario: the files the scenarios share with their plugins.
	dir string
	// bus is the plan's, or the run's own: the run closes it once it has published its end.
	bus *event.Bus[service.Event]
	// publish masks an event's error, then publishes it on bus.
	publish          func(service.Event)
	featurePublisher *featureEventPublisher
	// timeout bounds each scenario; zero means no deadline.
	timeout time.Duration
	results *scenarioResultCollector
	// report is nil when the plan asks for none.
	report *report.Writer
	// files is nil when the plan asks for no report.
	files        *telemetryFiles
	runPublisher *runEventPublisher
	admission    *runAdmission
}

func newRun(suites suitePlan, plan service.ExecutionPlan, plugins []service.Plugin, runner suiteRunner, build config.BuildInfo, cfg config.Configuration, mask *config.SecretMask, traceFiles traceFileRouter, scenarios, suitePool pond.Pool, submit func(task func()) error) (*run, error) {
	// A subpool of 0 would be the scenarios pool's whole size, and one above it panics: it was
	// sized when the process started, and GOMAXPROCS may have grown since.
	size := max(cfg.Concurrency, 1)
	if size > scenarios.MaxConcurrency() {
		return nil, fmt.Errorf("%w: concurrency %d: at most %d", config.ErrInvalid, size, scenarios.MaxConcurrency())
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
	var (
		writer *report.Writer
		files  *telemetryFiles
	)
	if plan.ReportDir != "" {
		var err error
		if writer, err = report.NewWriter(plan.ReportDir, planned, plugins, build, cfg); err != nil {
			return nil, err
		}
		files = newTelemetryFiles(traceFiles, plan.ReportDir, planned)
	}
	dir, err := os.MkdirTemp("", "sauron-*")
	if err != nil {
		return nil, fmt.Errorf("execution: run dir: %w", err)
	}
	slotsCtx, stopSlots := context.WithCancel(scenarios.Context())
	// Nothing above may attach a subscriber: a run refused there leaves the bus as it found it.
	bus := plan.Events
	if bus == nil {
		bus = event.New[service.Event]()
	}
	first, err := bus.Attach(submit, results.consume)
	if err == nil && writer != nil {
		if _, err = bus.Attach(submit, writer.Consume); err != nil {
			first.Close()
		}
	}
	if err != nil {
		stopSlots()
		err = fmt.Errorf("execution: subscribe: %w", err)
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			err = errors.Join(err, fmt.Errorf("execution: remove run dir: %w", rmErr))
		}
		return nil, err
	}
	publish := newMaskedPublish(mask, bus)
	return &run{
		id:           id,
		name:         plan.Name,
		path:         path,
		suitePlan:    suites,
		features:     features,
		planned:      planned,
		runner:       runner,
		slots:        scenarios.NewSubpool(size, pond.WithContext(slotsCtx)),
		suitePool:    suitePool,
		stopSlots:    stopSlots,
		dir:          dir,
		bus:          bus,
		publish:      publish,
		timeout:      cfg.Execution.ScenarioTimeout,
		results:      results,
		report:       writer,
		files:        files,
		runPublisher: &runEventPublisher{publish: publish, files: files},
		admission:    &runAdmission{submit: submit, publish: publish, drain: plan.Drain},

		featurePublisher: newFeatureEventPublisher(publish, planned),
	}, nil
}

// start publishes the run's start and end, around its suites, then closes the bus and waits
// for its subscribers: the results and the report are whole once it returns.
func (r *run) start(ctx context.Context) error {
	r.runPublisher.started(service.RunStartedEvent{
		RunID: r.id, Name: r.name, Path: r.path, At: time.Now(), Features: r.features, Scenarios: r.planned,
	})
	admission, stopAdmitting, err := r.admission.admit(ctx)
	if err != nil {
		err = fmt.Errorf("execution: admission: %w", err)
	} else {
		err = r.runSuites(ctx, admission)
		stopAdmitting()
	}
	r.runPublisher.finished(err)
	r.bus.Close()
	r.bus.Wait()
	return err
}

// suites builds the run's suites: the groups by name, at 1 each, then the ungrouped suite at the
// run's concurrency, all drawing their scenarios' slots from the run's subpool.
func (r *run) suites(admission context.Context) []suite {
	build := func(spec suiteSpec, concurrency int) suite {
		return suite{
			Group: spec.Group, Features: spec.Features, Tags: spec.Tags, Concurrency: concurrency, Slots: r.slots,
			Admission: admission, Root: r.dir, Publish: r.publish, FeaturePublisher: r.featurePublisher, TelemetryFiles: r.files, Timeout: r.timeout,
		}
	}
	suites := make([]suite, 0, len(r.suitePlan.Groups)+1)
	for _, group := range r.suitePlan.Groups {
		suites = append(suites, build(group, 1))
	}
	if r.suitePlan.Ungrouped != nil {
		suites = append(suites, build(*r.suitePlan.Ungrouped, r.slots.MaxConcurrency()))
	}
	return suites
}

// runSuites starts every suite at once, each a task of the unbounded suites pool, since a suite
// keeps its task for as long as its scenarios run. Each suite is a task of its own, not of
// a pond group, which would start no task once one failed. A suite's panic is its task's
// error, since the pool recovers none.
func (r *run) runSuites(ctx, admission context.Context) error {
	suites := r.suites(admission)
	tasks := make([]pond.Task, 0, len(suites))
	for _, s := range suites {
		tasks = append(tasks, r.suitePool.SubmitErr(recovered(func() error { return r.runner.Run(ctx, s) })))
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

// close ends the slots' context, gives the report's first error, then the telemetry files',
// and removes the run's folder.
func (r *run) close() error {
	r.stopSlots()
	var errs []error
	if r.report != nil {
		errs = append(errs, r.report.Err())
	}
	if r.files != nil {
		errs = append(errs, r.files.err())
	}
	if err := os.RemoveAll(r.dir); err != nil {
		errs = append(errs, fmt.Errorf("execution: remove run dir: %w", err))
	}
	return errors.Join(errs...)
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

// recovered makes a panic of task its error, in the text pond's own recovery gives it: the tree's pools have none.
func recovered(task func() error) func() error {
	return func() (err error) {
		defer func() {
			if p := recover(); p != nil {
				if e, ok := p.(error); ok {
					err = fmt.Errorf("%w: %w, %s", pond.ErrPanic, e, debug.Stack())
				} else {
					err = fmt.Errorf("%w: %v, %s", pond.ErrPanic, p, debug.Stack())
				}
			}
		}()
		return task()
	}
}
