package service

import messages "github.com/cucumber/messages/go/v34"

// Source is one feature file: where it was found, and the book it belongs to, if any.
type Source struct {
	Path string
	// Book is the book's name, its directory's base name; empty for a feature file given
	// directly.
	Book string
}

type Feature struct {
	Source   Source
	Contents []byte
	Pickles  []*messages.Pickle
}

type Scenario struct {
	Source Source
	*messages.Pickle
}

func (s Scenario) Line() int64 {
	if s.Pickle == nil || s.Location == nil {
		return 0
	}
	return s.Location.Line
}

type ExecutionPlan struct {
	// LogDir, when set, receives one execution log per scenario:
	// <LogDir>/[<book>/]<feature>/<scenario>.log.
	LogDir string
	// Path is a book (a directory) or a feature file.
	Path string
}

// ExecutionResult is the outcome of every feature file, sorted by path.
type ExecutionResult struct {
	Features []FeatureResult
}

// Passed tells whether every feature file passed.
func (r *ExecutionResult) Passed() bool {
	for _, u := range r.Features {
		if !u.Passed() {
			return false
		}
	}
	return true
}

// FeatureResult is the outcome of one feature file and of each of its scenarios.
type FeatureResult struct {
	Source    Source
	Scenarios []ScenarioResult
}

// Passed tells whether the feature file passed: every one of its scenarios passed.
func (u FeatureResult) Passed() bool {
	for _, s := range u.Scenarios {
		if s.Outcome != OutcomePassed {
			return false
		}
	}
	return true
}

// ScenarioResult is the outcome of one scenario.
type ScenarioResult struct {
	Scenario Scenario
	Outcome  Outcome
	Err      error
}

// Outcome is the result of one scenario.
type Outcome int

const (
	// OutcomePassed means every step passed.
	OutcomePassed Outcome = iota + 1
	// OutcomeFailed means a step ran and did not hold.
	OutcomeFailed
	// OutcomeErrored means the scenario could not be executed: a step the vocabulary
	// does not know, a misconfigured service, an unreachable system.
	OutcomeErrored
	// OutcomeSkipped means the run was cancelled before the scenario started.
	OutcomeSkipped
)

func (o Outcome) String() string {
	switch o {
	case OutcomePassed:
		return "passed"
	case OutcomeFailed:
		return "failed"
	case OutcomeErrored:
		return "errored"
	case OutcomeSkipped:
		return "skipped"
	default:
		return "unknown"
	}
}
