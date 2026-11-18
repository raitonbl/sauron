package run

import "github.com/delfimarime/hecate/cli/internal/engine/orchestrator"

// Request names what to run.
type Request struct {
	// Paths are books (directories) or feature files.
	Paths []string
	// LogDir, when set, receives one execution log per scenario:
	// <LogDir>/[<book>/]<feature>/<scenario>.log.
	LogDir string
}

// Result is the outcome of every unit, in the order given.
type Result = orchestrator.Result
