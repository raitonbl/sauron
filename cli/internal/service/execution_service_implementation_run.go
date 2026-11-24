package service

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/cucumber/godog"
)

type run struct {
	logs     scenarioLogs
	features []godog.Feature
	// sources are the suite's feature files by path, which is each pickle's Uri.
	sources map[string]Source
	// expected counts the scenarios godog runs: those with at least one step.
	expected int
	// stepless are the scenarios without a step, which godog fails before any hook
	// runs; the run records them itself.
	stepless []Scenario

	mu      sync.Mutex
	results []ScenarioResult
}

func newRun(s suite) *run {
	r := &run{logs: s.Logs, sources: make(map[string]Source, len(s.Features))}
	for _, f := range s.Features {
		r.sources[f.Source.Path] = f.Source
		if len(f.Pickles) > 0 {
			r.features = append(r.features, godog.Feature{Name: f.Source.Path, Contents: f.Contents})
		}
		for _, pickle := range f.Pickles {
			if len(pickle.Steps) == 0 {
				r.stepless = append(r.stepless, Scenario{Source: f.Source, Pickle: pickle})
				continue
			}
			r.expected++
		}
	}
	return r
}

var (
	errSetup   = errors.New("executor")
	errSkipped = errors.New("executor: run cancelled")
)

func (r *run) record(scenario Scenario, undefined string, err error) {
	result := ScenarioResult{Scenario: scenario, Outcome: OutcomePassed}
	switch {
	case err == nil:
	case errors.Is(err, errSkipped):
		result.Outcome, result.Err = OutcomeSkipped, err
	case errors.Is(err, godog.ErrUndefined) && undefined != "":
		notImplemented := fmt.Errorf("%w: %q", ErrNotImplemented, undefined)
		// godog wraps the undefined step's error once; anything else joined it.
		if errors.Unwrap(err) != godog.ErrUndefined { //nolint:errorlint // the bare error, not one wrapping it
			notImplemented = errors.Join(notImplemented, err)
		}
		result.Outcome, result.Err = OutcomeErrored, notImplemented
	case errors.Is(err, godog.ErrUndefined), errors.Is(err, godog.ErrPending), errors.Is(err, errSetup):
		result.Outcome, result.Err = OutcomeErrored, err
	default:
		result.Outcome, result.Err = OutcomeFailed, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = append(r.results, result)
}

func (r *run) recordStepless(scenario Scenario) {
	errs := []error{fmt.Errorf("%w: %q", errNoSteps, scenario.Name)}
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

func (r *run) scenario(p *godog.Scenario) Scenario {
	return Scenario{Source: r.sources[p.Uri], Pickle: p}
}

func (r *run) report() *report {
	results := slices.Clone(r.results)
	slices.SortStableFunc(results, writtenOrder)
	return &report{Scenarios: results}
}

// writtenOrder sorts results by feature file, then in the order written: by line, then
// by AST ids.
func writtenOrder(a, b ScenarioResult) int {
	return cmp.Or(
		strings.Compare(a.Scenario.Source.Path, b.Scenario.Source.Path),
		cmp.Compare(a.Scenario.Line(), b.Scenario.Line()),
		strings.Compare(strings.Join(a.Scenario.AstNodeIds, ","), strings.Join(b.Scenario.AstNodeIds, ",")),
	)
}
