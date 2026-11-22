package service

import (
	"context"
	"errors"
	"io"
	"time"
)

// errNoSteps is the error of a scenario without a step: it checks nothing, so it never
// passes.
var errNoSteps = errors.New("executor: scenario has no steps")

// executor runs one batch and reports the outcome of each of its scenarios.
type executor interface {
	Execute(ctx context.Context, b batch) (*report, error)
}

// batch is one feature file and how to run it. Its scenarios run one after another, in
// the order written.
type batch struct {
	Feature Feature
	// Root is the run's folder, in which the feature's folder is made.
	Root string
	// Logs opens each scenario's execution log; nil discards them.
	Logs scenarioLogs
	// Timeout bounds each scenario: its ctx has that deadline from the start of the
	// scenario until its AfterScenario hooks, which run without it so that a scenario
	// that ran out of time still cleans up. Zero means no deadline.
	Timeout time.Duration
}

// scenarioLogs opens the execution log of one scenario. Batches running in parallel share
// it, so Open is called from several goroutines.
type scenarioLogs interface {
	Open(scenario Scenario) (io.WriteCloser, error)
}

// report is the outcome of every scenario of an batch, in the order of the
// features and of the scenarios in each.
type report struct {
	Scenarios []ScenarioResult
}
