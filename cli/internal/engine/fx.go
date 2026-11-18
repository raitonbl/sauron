// Package engine composes the orchestrator, which decides how books and feature files
// run, and the executor, which runs a collection of features as one Gherkin execution.
package engine

import (
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/engine/executor"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
)

// NewFxOptions provides the Orchestrator and the Executor it runs on.
func NewFxOptions() fx.Option {
	return fx.Options(
		executor.NewFxOptions(),
		orchestrator.NewFxOptions(),
	)
}
