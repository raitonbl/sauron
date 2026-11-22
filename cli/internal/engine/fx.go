// Package engine composes the orchestrator, which decides how books and feature files
// run, and the executor, which runs a collection of features as one Gherkin execution.
package engine

import (
	"go.uber.org/fx"

	"github.com/delfimarime/sauron/cli/internal/engine/executor"
	"github.com/delfimarime/sauron/cli/internal/engine/language"
	"github.com/delfimarime/sauron/cli/internal/engine/orchestrator"
)

// NewFxOptions provides the Orchestrator, the Executor it runs on and the language Parser.
func NewFxOptions() fx.Option {
	return fx.Options(
		language.NewFxOptions(),
		executor.NewFxOptions(),
		orchestrator.NewFxOptions(),
	)
}
