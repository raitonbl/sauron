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
