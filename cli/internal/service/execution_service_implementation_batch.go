package service

import (
	"context"
	"errors"
	"io"
	"time"
)

var errNoSteps = errors.New("executor: scenario has no steps")

type executor interface {
	Execute(ctx context.Context, b batch) (*report, error)
}

type batch struct {
	Feature Feature
	Root    string
	Logs    scenarioLogs
	// Timeout bounds each scenario: its ctx has that deadline from the start of the
	// scenario until its AfterScenario hooks, which run without it so that a scenario
	// that ran out of time still cleans up. Zero means no deadline.
	Timeout time.Duration
}

// scenarioLogs is shared by the batches running in parallel, so Open is called from several goroutines.
type scenarioLogs interface {
	Open(scenario Scenario) (io.WriteCloser, error)
}

type report struct {
	Scenarios []ScenarioResult
}
