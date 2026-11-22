// Package orchestrator decides how the paths a user gives are run: it resolves them
// into units of test, parses every feature file before anything runs, and hands each
// unit to the executor as one execution. A book is one execution and passes or fails
// as a whole; a feature file given directly is an execution of its own.
package orchestrator

import (
	"context"

	"github.com/delfimarime/sauron/cli/internal/engine/executor"
)

// Orchestrator runs a plan, unit by unit.
type Orchestrator interface {
	Run(ctx context.Context, plan Plan) (*Result, error)
}

type Plan struct {
	// LogDir, when set, receives one execution log per scenario:
	// <LogDir>/[<book>/]<feature>/<scenario>.log.
	LogDir string
	// Paths are books (directories) or feature files.
	Paths []string
}

// Result is the outcome of every unit, in the order given.
type Result struct {
	Units []UnitResult
}

// Passed tells whether every unit passed.
func (r *Result) Passed() bool {
	for _, u := range r.Units {
		if !u.Passed() {
			return false
		}
	}
	return true
}

// UnitResult is the outcome of one unit and of each of its scenarios.
type UnitResult struct {
	Unit      Unit
	Scenarios []executor.ScenarioResult
}

// Passed tells whether the unit passed: every one of its scenarios passed.
func (u UnitResult) Passed() bool {
	for _, s := range u.Scenarios {
		if s.Outcome != executor.OutcomePassed {
			return false
		}
	}
	return true
}
