package integration

import (
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
)

type SentenceCatalog interface {
	// Sauron's sentences first, then each plugin's in plugin-name order, each in declaration order.
	// Those the configured engine cannot carry out are kept, marked Unsupported.
	Definitions() []SentenceDefinition
	// ErrUndefinedStep when no sentence matches; a value holding a dynamic value is not checked.
	Check(text string) error
	// A sentence s's engine cannot carry out is bound all the same, and fails with the reason.
	Bind(sc StepRegistry, b *runtime.Binder, s ScenarioScope) error
}

type StepRegistry interface {
	Step(expr, stepFunc any)
}

type ScenarioScope struct {
	Driver builtin.Driver
	Tools  builtin.Toolkit
	State  *runtime.State
}
