// Package executor runs a collection of feature files as one Gherkin execution, on
// cucumber/godog. It knows nothing of books: the orchestrator decides which features
// run together and hands them over with the execution's hooks, logs and concurrency.
package executor

import (
	"context"
	"errors"
	"io"
	"time"

	messages "github.com/cucumber/messages/go/v34"

	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

// ErrNotImplemented is the error of a step that no sentence of the vocabulary matches
// yet. Until the vocabulary exists every step is one.
//
// ErrNoSteps is the error of a scenario without a step: it checks nothing, so it never
// passes.
var (
	ErrNotImplemented = errors.New("executor: step not implemented")
	ErrNoSteps        = errors.New("executor: scenario has no steps")
)

// Executor runs one execution and reports the outcome of each of its scenarios.
type Executor interface {
	Execute(ctx context.Context, execution Execution) (*Report, error)
}

// Execution is a collection of features run together, with how to run them.
type Execution struct {
	// Features are the feature files of the execution.
	Features []language.Feature
	// Hooks run around every scenario and every step, in the order given.
	Hooks Hooks
	// Logs opens each scenario's execution log; nil discards them.
	Logs Logs
	// Concurrency is how many scenarios run at once, across the features; below 1
	// means 1, one after another.
	Concurrency int
	// Timeout bounds each scenario: its ctx has that deadline from the start of the
	// scenario until its AfterScenario hooks, which run without it so that a scenario
	// that ran out of time still cleans up. Zero means no deadline.
	Timeout time.Duration
}

// Logs opens the execution log of one scenario. With a concurrency above 1, Open is
// called from several goroutines.
type Logs interface {
	Open(scenario language.Scenario) (io.WriteCloser, error)
}

// Hooks run around the scenarios and steps of an execution. A hook that returns an
// error fails the scenario.
type Hooks struct {
	BeforeScenario []BeforeScenarioHook
	AfterScenario  []AfterScenarioHook
	BeforeStep     []BeforeStepHook
	AfterStep      []AfterStepHook
}

// BeforeScenarioHook runs before a scenario's first step.
type BeforeScenarioHook func(ctx context.Context, scenario language.Scenario) (context.Context, error)

// AfterScenarioHook runs after a scenario's last step, with the scenario's error.
type AfterScenarioHook func(ctx context.Context, scenario language.Scenario, err error) (context.Context, error)

// BeforeStepHook runs before a step.
type BeforeStepHook func(ctx context.Context, step *messages.PickleStep) (context.Context, error)

// AfterStepHook runs after a step, with the step's error.
type AfterStepHook func(ctx context.Context, step *messages.PickleStep, err error) (context.Context, error)

// Report is the outcome of every scenario of an execution, in the order of the
// features and of the scenarios in each.
type Report struct {
	Scenarios []ScenarioResult
}

// ScenarioResult is the outcome of one scenario.
type ScenarioResult struct {
	Scenario language.Scenario
	Outcome  Outcome
	Err      error
}
