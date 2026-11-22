package plugin

import (
	"context"

	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/cli/internal/integration/runtime"
	"github.com/delfimarime/hecate/plugin-sdk/extension"
	"github.com/delfimarime/hecate/plugin-sdk/step"
)

type Registry interface {
	// BindTo binds the plugins' sentences to sc with b. Each call sends the plugin the
	// scenario's shared values, Git ref and workflow from shared, and applies the
	// changes it returns to shared before the step ends.
	BindTo(sc *godog.ScenarioContext, b *runtime.Binder, shared Shared)
	// Check reports the values of a step's text, matched by a plugin's sentence, that
	// its custom types refuse, as the step would when it runs. A value holding a dynamic
	// value is not checked, and a text no plugin's sentence matches passes.
	Check(text string) error
	// Sentences are the started plugins' sentences, in the order the plugins declare
	// them, plugins in name order.
	Sentences() []Sentence
}

// Sentence is a sentence a started plugin declares.
type Sentence struct {
	Plugin string
	extension.Capability
}

// Shared is what a plugin's sentence reads and writes of its scenario's State.
type Shared interface {
	step.Values
	GitRef() (step.GitRef, bool)
	Workflow() (step.Workflow, bool)
}

// ExtensionFactory starts an extension plugin; GrpcBasedExtensionFactory is the one
// Hecate uses.
type ExtensionFactory interface {
	New(context.Context, extension.Configuration) (Extension, error)
}
