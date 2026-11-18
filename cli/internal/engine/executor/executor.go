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
	if run.expected == 0 {
		return &Report{}, nil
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
	e.logger.Debug("execution finished",
		zap.Int("features", len(run.features)), zap.Int("scenarios", len(run.results)), zap.Int("godog.status", status))
	if len(run.results) != run.expected {
		return nil, fmt.Errorf("executor: godog ran %d of %d scenarios (status %d)", len(run.results), run.expected, status)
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
	expected  int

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
		r.expected += len(feature.Pickles)
	}
	return r
}

// scenarioState is what one scenario carries in its context between hooks.
type scenarioState struct {
	undefined string
	log       io.WriteCloser
}

type stateKey struct{}

func (r *run) initialize(sc *godog.ScenarioContext) {
	sc.Before(r.beforeScenario)
	sc.StepContext().Before(r.beforeStep)
	sc.StepContext().After(r.afterStep)
	sc.After(r.afterScenario)
}

// beforeScenario opens the scenario's log, then runs the BeforeScenario hooks.
func (r *run) beforeScenario(ctx context.Context, p *godog.Scenario) (context.Context, error) {
	scenario := r.scenario(p)
	log, err := r.logs.Open(scenario)
	if err != nil {
		return ctx, fmt.Errorf("%w: %w", errSetup, err)
	}
	ctx = context.WithValue(ctx, stateKey{}, &scenarioState{log: log})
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
		return ctx, logErr
	}
	var hookErr error
	for _, hook := range r.execution.Hooks.AfterStep {
		if ctx, hookErr = hook(ctx, st, err); hookErr != nil {
			return ctx, hookErr
		}
	}
	return ctx, nil
}

// afterScenario runs the AfterScenario hooks, closes the scenario's log and records
// its result.
func (r *run) afterScenario(ctx context.Context, p *godog.Scenario, err error) (context.Context, error) {
	scenario := r.scenario(p)
	var hookErr error
	for _, hook := range r.execution.Hooks.AfterScenario {
		if ctx, hookErr = hook(ctx, scenario, err); hookErr != nil {
			err = errors.Join(err, hookErr)
		}
	}
	state, _ := ctx.Value(stateKey{}).(*scenarioState)
	if state != nil {
		if closeErr := state.log.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("%w: close log: %w", errSetup, closeErr))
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
)

func (r *run) record(scenario language.Scenario, state *scenarioState, err error) {
	result := ScenarioResult{Scenario: scenario, Outcome: OutcomePassed}
	switch {
	case err == nil:
	case errors.Is(err, godog.ErrUndefined) && state != nil:
		result.Outcome, result.Err = OutcomeErrored, fmt.Errorf("%w: %q", ErrNotImplemented, state.undefined)
	case errors.Is(err, godog.ErrUndefined), errors.Is(err, godog.ErrPending), errors.Is(err, errSetup):
		result.Outcome, result.Err = OutcomeErrored, err
	default:
		result.Outcome, result.Err = OutcomeFailed, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = append(r.results, result)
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
