package executor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/cucumber/godog"
	"github.com/spf13/afero"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/app/telemetry"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

// executor runs executions on godog. Its vocabulary is still empty, so every step is
// undefined and every scenario errors with ErrNotImplemented.
type executor struct {
	logger *zap.Logger
}

// New returns the godog-based Executor.
func New(logger *zap.Logger) Executor {
	return &executor{logger: logger.Named("executor")}
}

func (e *executor) Execute(ctx context.Context, execution Execution) (*Report, error) {
	run := newRun(execution)
	for _, scenario := range run.stepless {
		run.recordStepless(scenario)
	}
	if run.expected == 0 {
		return run.report(), nil
	}
	suite := godog.TestSuite{
		Name:                "hecate",
		ScenarioInitializer: run.initialize,
		Options: &godog.Options{
			DefaultContext:  ctx,
			Strict:          true,
			Format:          "progress",
			Output:          io.Discard,
			FeatureContents: run.features,
			Concurrency:     max(1, execution.Concurrency),
			// godog reads ./features when it has nothing else; it never should.
			FS: afero.NewIOFS(afero.NewMemMapFs()),
		},
	}
	status := suite.Run()
	telemetry.WithTrace(ctx, e.logger).Debug("execution finished",
		zap.Int("features", len(run.features)), zap.Int("scenarios", len(run.results)), zap.Int("godog.status", status))
	if ran := len(run.results) - len(run.stepless); ran != run.expected {
		return nil, fmt.Errorf("executor: godog ran %d of %d scenarios (status %d)", ran, run.expected, status)
	}
	return run.report(), nil
}

// run is the state of one execution: the features handed to godog and the results
// its hooks record.
type run struct {
	execution Execution
	logs      Logs
	features  []godog.Feature
	sources   map[string]language.Source
	order     map[string]int
	// expected counts the scenarios godog runs: those with at least one step.
	expected int
	// stepless are the scenarios without a step, which godog fails before any hook
	// runs; the run records them itself.
	stepless []language.Scenario

	mu      sync.Mutex
	results []ScenarioResult
}

func newRun(execution Execution) *run {
	r := &run{
		execution: execution,
		logs:      execution.Logs,
		sources:   make(map[string]language.Source, len(execution.Features)),
		order:     make(map[string]int, len(execution.Features)),
	}
	if r.logs == nil {
		r.logs = discardLogs{}
	}
	for i, feature := range execution.Features {
		// The feature's name becomes each pickle's URI, which maps it back to its source.
		r.features = append(r.features, godog.Feature{Name: feature.Source.Path, Contents: feature.Contents})
		r.sources[feature.Source.Path] = feature.Source
		r.order[feature.Source.Path] = i
		for _, pickle := range feature.Pickles {
			if len(pickle.Steps) == 0 {
				r.stepless = append(r.stepless, language.Scenario{Source: feature.Source, Pickle: pickle})
				continue
			}
			r.expected++
		}
	}
	return r
}

// scenarioState is what one scenario carries in its context between hooks.
type scenarioState struct {
	undefined string
	log       io.WriteCloser
	// errs are the errors the run's own hooks raised, which godog merges with the
	// undefined step's error; record keeps them when it reports the undefined step.
	errs []error
	// cancel releases the scenario's deadline.
	cancel context.CancelFunc
}

// fail remembers err on the state of the scenario ctx belongs to and returns it.
func fail(ctx context.Context, err error) error {
	if state, ok := ctx.Value(stateKey{}).(*scenarioState); ok {
		state.errs = append(state.errs, err)
	}
	return err
}

type stateKey struct{}

func (r *run) initialize(sc *godog.ScenarioContext) {
	sc.Before(r.beforeScenario)
	sc.StepContext().Before(r.beforeStep)
	sc.StepContext().After(r.afterStep)
	sc.After(r.afterScenario)
}

// beforeScenario skips the scenario once the run is cancelled; otherwise it opens the
// scenario's log and bounds its ctx by the execution's timeout, then runs the
// BeforeScenario hooks.
func (r *run) beforeScenario(ctx context.Context, p *godog.Scenario) (context.Context, error) {
	if err := ctx.Err(); err != nil {
		return ctx, fmt.Errorf("%w: %w", errSkipped, err)
	}
	scenario := r.scenario(p)
	log, err := r.logs.Open(scenario)
	if err != nil {
		return ctx, fmt.Errorf("%w: %w", errSetup, err)
	}
	state := &scenarioState{log: log, cancel: func() {}}
	if r.execution.Timeout > 0 {
		ctx, state.cancel = context.WithTimeout(ctx, r.execution.Timeout)
	}
	ctx = context.WithValue(ctx, stateKey{}, state)
	for _, hook := range r.execution.Hooks.BeforeScenario {
		if ctx, err = hook(ctx, scenario); err != nil {
			return ctx, err
		}
	}
	return ctx, nil
}

// beforeStep logs the step, then runs the BeforeStep hooks.
func (r *run) beforeStep(ctx context.Context, st *godog.Step) (context.Context, error) {
	if err := writeLog(ctx, "step: %s\n", st.Text); err != nil {
		return ctx, err
	}
	var err error
	for _, hook := range r.execution.Hooks.BeforeStep {
		if ctx, err = hook(ctx, st); err != nil {
			return ctx, err
		}
	}
	return ctx, nil
}

// afterStep logs the step's status and remembers the first undefined step, then runs
// the AfterStep hooks.
func (r *run) afterStep(ctx context.Context, st *godog.Step, status godog.StepResultStatus, err error) (context.Context, error) {
	if state, ok := ctx.Value(stateKey{}).(*scenarioState); ok && status == godog.StepUndefined && state.undefined == "" {
		state.undefined = st.Text
	}
	if logErr := writeLog(ctx, "  %s\n", status); logErr != nil {
		return ctx, fail(ctx, logErr)
	}
	var hookErr error
	for _, hook := range r.execution.Hooks.AfterStep {
		if ctx, hookErr = hook(ctx, st, err); hookErr != nil {
			return ctx, fail(ctx, hookErr)
		}
	}
	return ctx, nil
}

// afterScenario releases the scenario's deadline, runs the AfterScenario hooks
// without it, closes the scenario's log and records its result.
func (r *run) afterScenario(ctx context.Context, p *godog.Scenario, err error) (context.Context, error) {
	scenario := r.scenario(p)
	if errors.Is(err, errSkipped) {
		r.record(scenario, nil, err)
		return ctx, nil
	}
	if state, ok := ctx.Value(stateKey{}).(*scenarioState); ok {
		state.cancel()
		ctx = context.WithoutCancel(ctx)
	}
	var hookErr error
	for _, hook := range r.execution.Hooks.AfterScenario {
		if ctx, hookErr = hook(ctx, scenario, err); hookErr != nil {
			err = errors.Join(err, fail(ctx, hookErr))
		}
	}
	state, _ := ctx.Value(stateKey{}).(*scenarioState)
	if state != nil {
		if closeErr := state.log.Close(); closeErr != nil {
			err = errors.Join(err, fail(ctx, fmt.Errorf("%w: close log: %w", errSetup, closeErr)))
		}
	}
	r.record(scenario, state, err)
	return ctx, nil
}

// writeLog writes to the log of the scenario ctx belongs to.
func writeLog(ctx context.Context, format string, args ...any) error {
	state, ok := ctx.Value(stateKey{}).(*scenarioState)
	if !ok {
		return nil
	}
	if _, err := fmt.Fprintf(state.log, format, args...); err != nil {
		return fmt.Errorf("%w: write log: %w", errSetup, err)
	}
	return nil
}

var (
	// errSetup marks an error of the execution itself, such as a log that cannot be
	// opened, rather than of a step.
	errSetup = errors.New("executor")
	// errSkipped marks a scenario that did not start because the run was cancelled.
	errSkipped = errors.New("executor: run cancelled")
)

func (r *run) record(scenario language.Scenario, state *scenarioState, err error) {
	result := ScenarioResult{Scenario: scenario, Outcome: OutcomePassed}
	switch {
	case err == nil:
	case errors.Is(err, errSkipped):
		result.Outcome, result.Err = OutcomeSkipped, err
	case errors.Is(err, godog.ErrUndefined) && state != nil:
		undefined := fmt.Errorf("%w: %q", ErrNotImplemented, state.undefined)
		result.Outcome, result.Err = OutcomeErrored, errors.Join(append([]error{undefined}, state.errs...)...)
	case errors.Is(err, godog.ErrUndefined), errors.Is(err, godog.ErrPending), errors.Is(err, errSetup):
		result.Outcome, result.Err = OutcomeErrored, err
	default:
		result.Outcome, result.Err = OutcomeFailed, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = append(r.results, result)
}

// recordStepless writes the log of a scenario without a step and records it as
// errored with ErrNoSteps: a scenario that checks nothing never passes.
func (r *run) recordStepless(scenario language.Scenario) {
	errs := []error{fmt.Errorf("%w: %q", ErrNoSteps, scenario.Name)}
	log, err := r.logs.Open(scenario)
	if err != nil {
		errs = append(errs, fmt.Errorf("%w: %w", errSetup, err))
	} else {
		if _, err := io.WriteString(log, "no steps\n"); err != nil {
			errs = append(errs, fmt.Errorf("%w: write log: %w", errSetup, err))
		}
		if err := log.Close(); err != nil {
			errs = append(errs, fmt.Errorf("%w: close log: %w", errSetup, err))
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = append(r.results, ScenarioResult{Scenario: scenario, Outcome: OutcomeErrored, Err: errors.Join(errs...)})
}

func (r *run) scenario(p *godog.Scenario) language.Scenario {
	return language.Scenario{Source: r.sources[p.Uri], Pickle: p}
}

// report orders the results as the features and their scenarios are written, whatever
// order concurrent scenarios finished in.
func (r *run) report() *Report {
	results := slices.Clone(r.results)
	slices.SortStableFunc(results, func(a, b ScenarioResult) int {
		return cmp.Or(
			cmp.Compare(r.order[a.Scenario.Uri], r.order[b.Scenario.Uri]),
			cmp.Compare(a.Scenario.Line(), b.Scenario.Line()),
			strings.Compare(strings.Join(a.Scenario.AstNodeIds, ","), strings.Join(b.Scenario.AstNodeIds, ",")),
		)
	})
	return &Report{Scenarios: results}
}

type discardLogs struct{}

func (discardLogs) Open(language.Scenario) (io.WriteCloser, error) {
	return nopCloser{io.Discard}, nil
}

type nopCloser struct{ io.Writer }

func (nopCloser) Close() error { return nil }
