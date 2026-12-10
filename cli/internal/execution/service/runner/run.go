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

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/execution/service/runner/report"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// One Run of the service, never reused.
type run struct {
	id          string
	name        string
	path        string
	suitePlan   suitePlan
	features    []model.Feature
	scenarios   []model.Scenario
	suiteRunner suiteRunner
	// The run's subpool of the scenarios pool: a scenario runs only while it holds one of its workers. It is never
	// stopped, since pond stops a pool on a goroutine of its process-wide pool: close ends its context instead,
	// which drops it from the scenarios pool's children. Every slot is back by then.
	slots     pond.Pool
	suitePool pond.Pool
	stopSlots context.CancelFunc
	// A folder per feature file of each suite, holding a folder per scenario: the files scenarios share with their plugins.
	workDir string
	// The plan's: the run closes it once it has published its end.
	bus     *event.Bus[model.Event]
	publish func(model.Event)
	// Zero means no deadline.
	scenarioTimeout time.Duration
	// Nil when the plan asks for none.
	reportWriter *report.Writer
	// Nil when the plan asks for no report.
	telemetryFiles *telemetryFiles
	runPublisher   *runEventPublisher
	admission      *runAdmission
}

func (s *planRunner) newRun(suites suitePlan, plan service.RunPlan) (*run, error) {
	// The plugins are read on each run: they are listed only once they have started.
	plugins := s.plugins.List()
	// A subpool of 0 would be the scenarios pool's whole size, and one above it panics: it was
	// sized when the process started, and GOMAXPROCS may have grown since.
	size := max(s.cfg.Concurrency, 1)
	if size > s.scenarioPondPool.MaxConcurrency() {
		return nil, fmt.Errorf("%w: concurrency %d: at most %d", config.ErrInvalid, size, s.scenarioPondPool.MaxConcurrency())
	}
	features, planned := featuresAndScenariosOf(suites.Features)
	path, err := pathOf(plan)
	if err != nil {
		return nil, err
	}
	id := plan.ID
	publish := newMaskedPublish(s.mask, plan.Events)
	var (
		writer *report.Writer
		files  *telemetryFiles
	)
	if plan.ReportDirectory != "" {
		var err error
		if writer, err = report.NewWriter(plan.ReportDirectory, plugins, s.build, s.cfg); err != nil {
			return nil, err
		}
		files = newTelemetryFiles(s.traceFiles, publish, plan.ReportDirectory, planned)
	}
	dir, err := os.MkdirTemp("", "sauron-*")
	if err != nil {
		return nil, fmt.Errorf("runner: run dir: %w", err)
	}
	// Nothing above may attach a subscriber: a run refused there leaves the bus as it found it.
	bus := plan.Events
	if writer != nil {
		_, err = bus.Attach(s.submitToAppPondPool, writer.Consume)
	}
	if err != nil {
		err = fmt.Errorf("runner: subscribe: %w", err)
		if rmErr := os.RemoveAll(dir); rmErr != nil {
			err = errors.Join(err, fmt.Errorf("runner: remove run dir: %w", rmErr))
		}
		return nil, err
	}
	slotsCtx, stopSlots := context.WithCancel(s.scenarioPondPool.Context())
	return &run{
		id:              id,
		name:            plan.Name,
		path:            path,
		suitePlan:       suites,
		features:        features,
		scenarios:       planned,
		suiteRunner:     s.runner,
		slots:           s.scenarioPondPool.NewSubpool(size, pond.WithContext(slotsCtx)),
		suitePool:       s.suitePondPool,
		stopSlots:       stopSlots,
		workDir:         dir,
		bus:             bus,
		publish:         publish,
		scenarioTimeout: s.cfg.Execution.ScenarioTimeout,
		reportWriter:    writer,
		telemetryFiles:  files,
		runPublisher:    &runEventPublisher{publish: publish, files: files},
		admission:       &runAdmission{submitToAppPondPool: s.submitToAppPondPool, publish: publish, drain: plan.Drain},
	}, nil
}

// Returns once the bus is closed and every subscriber has read the run: the report is whole by then.
func (r *run) execute(ctx context.Context) error {
	r.runPublisher.started(model.RunStartedEvent{
		RunID: r.id, Name: r.name, Path: r.path, At: time.Now(), Features: r.features, Scenarios: r.scenarios,
	})
	admission, err := r.admission.admit(ctx)
	if err != nil {
		err = fmt.Errorf("runner: admission: %w", err)
	} else {
		err = r.runSuites(ctx, admission)
		r.admission.stopAdmitting()
	}
	r.runPublisher.finished(err)
	r.bus.Close()
	r.bus.Wait()
	return err
}

// The groups by name, at concurrency 1 each, then the ungrouped suite at the run's.
func (r *run) suites(admission context.Context) []suite {
	build := func(spec suiteSpec, concurrency int) suite {
		return suite{
			ExecutionID: r.id, ExecutionName: r.name,
			Group: spec.Group, Features: spec.Features, TagFilter: spec.TagFilter, Concurrency: concurrency, Slots: r.slots,
			Admission: admission, RunWorkDir: r.workDir, Publish: r.publish, TelemetryFiles: r.telemetryFiles, Timeout: r.scenarioTimeout,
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

// Every suite starts at once, each a task of the unbounded suites pool: a suite keeps its task while its scenarios run.
// Not a pond group, which starts no task once one failed. A suite's panic is its task's error: the pool recovers none.
// A suite's error already starts with "runner: ", so it is returned as it is.
func (r *run) runSuites(ctx, admission context.Context) error {
	suites := r.suites(admission)
	tasks := make([]pond.Task, 0, len(suites))
	for _, s := range suites {
		tasks = append(tasks, r.suitePool.SubmitErr(panicAsError(func() error { return r.suiteRunner.Run(ctx, s) })))
	}
	var first error
	for _, task := range tasks {
		if err := task.Wait(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Ends the slots' context and removes the run's folder; returns the report's first error, then the telemetry files'.
func (r *run) close() error {
	r.stopSlots()
	var errs []error
	if r.reportWriter != nil {
		errs = append(errs, r.reportWriter.Err())
	}
	if r.telemetryFiles != nil {
		errs = append(errs, r.telemetryFiles.err())
	}
	if err := os.RemoveAll(r.workDir); err != nil {
		errs = append(errs, fmt.Errorf("runner: remove run dir: %w", err))
	}
	return errors.Join(errs...)
}

// A Git project's URI as it is, else the absolute path.
func pathOf(plan service.RunPlan) (string, error) {
	if plan.Source != nil && plan.Source.URI != "" {
		return plan.Path, nil
	}
	path, err := filepath.Abs(plan.Path)
	if err != nil {
		return "", fmt.Errorf("runner: plan path: %w", err)
	}
	return path, nil
}

func featuresAndScenariosOf(features []model.FeatureFile) ([]model.Feature, []model.Scenario) {
	plannedFeatures := make([]model.Feature, 0, len(features))
	var planned []model.Scenario
	for _, f := range features {
		plannedFeatures = append(plannedFeatures, model.Feature{ID: f.ID, Name: f.Name, Description: f.Description, Preset: f.Preset, Source: f.Source})
		for _, p := range f.Pickles {
			keywords := make([]string, 0, len(p.Steps))
			lines := make([]int64, 0, len(p.Steps))
			for _, step := range p.Steps {
				keywords = append(keywords, f.KeywordOf(step))
				lines = append(lines, f.LineOf(step))
			}
			planned = append(planned, model.Scenario{
				Pickle: model.SourcedPickle{Source: f.Source, Pickle: p}, FeatureID: f.ID, Group: f.GroupOf(p), StepKeywords: keywords, StepLines: lines,
			})
		}
	}
	report.AssignDirectories(planned)
	return plannedFeatures, planned
}

// In the text pond's own recovery gives a panic: the app's pools recover none.
func panicAsError(task func() error) func() error {
	return func() (err error) {
		defer func() {
			if p := recover(); p != nil {
				if e, ok := p.(error); ok {
					err = fmt.Errorf("runner: %w: %w, %s", pond.ErrPanic, e, debug.Stack())
				} else {
					err = fmt.Errorf("runner: %w: %v, %s", pond.ErrPanic, p, debug.Stack())
				}
			}
		}()
		return task()
	}
}
