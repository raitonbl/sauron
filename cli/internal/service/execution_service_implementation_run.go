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

// run is the state of one batch: the features handed to godog and the results
// its hooks record.
type run struct {
	logs     scenarioLogs
	features []godog.Feature
	sources  map[string]Source
	order    map[string]int
	// expected counts the scenarios godog runs: those with at least one step.
	expected int
	// stepless are the scenarios without a step, which godog fails before any hook
	// runs; the run records them itself.
	stepless []Scenario

	mu      sync.Mutex
	results []ScenarioResult
}

func newRun(b batch) *run {
	r := &run{
		logs:    b.Logs,
		sources: make(map[string]Source, len(b.Features)),
		order:   make(map[string]int, len(b.Features)),
	}
	if r.logs == nil {
		r.logs = discardLogs{}
	}
	for i, feature := range b.Features {
		// The feature's name becomes each pickle's URI, which maps it back to its source.
		r.features = append(r.features, godog.Feature{Name: feature.Source.Path, Contents: feature.Contents})
		r.sources[feature.Source.Path] = feature.Source
		r.order[feature.Source.Path] = i
		for _, pickle := range feature.Pickles {
			if len(pickle.Steps) == 0 {
				r.stepless = append(r.stepless, Scenario{Source: feature.Source, Pickle: pickle})
				continue
			}
			r.expected++
		}
	}
	return r
}

var (
	// errSetup marks an error of the batch itself, such as a log that cannot be
	// opened, rather than of a step.
	errSetup = errors.New("executor")
	// errSkipped marks a scenario that did not start because the run was cancelled.
	errSkipped = errors.New("executor: run cancelled")
)

// record records the scenario's result from err, what godog accumulated; undefined is
// the text of its first undefined step, if any.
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

// recordStepless writes the log of a scenario without a step and records it as
// errored with errNoSteps: a scenario that checks nothing never passes.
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

// report orders the results as the features and their scenarios are written, whatever
// order concurrent scenarios finished in.
func (r *run) report() *report {
	results := slices.Clone(r.results)
	slices.SortStableFunc(results, func(a, b ScenarioResult) int {
		return cmp.Or(
			cmp.Compare(r.order[a.Scenario.Uri], r.order[b.Scenario.Uri]),
			cmp.Compare(a.Scenario.Line(), b.Scenario.Line()),
			strings.Compare(strings.Join(a.Scenario.AstNodeIds, ","), strings.Join(b.Scenario.AstNodeIds, ",")),
		)
	})
	return &report{Scenarios: results}
}
