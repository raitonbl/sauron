package plugin

import (
	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// Shared is what a plugin's sentence reads and writes of its scenario's State.
type Shared interface {
	step.Values
	GitRef() (step.GitRef, bool)
	Workflow() (step.Workflow, bool)
}

// ExtensionFactory launches an extension plugin; GrpcBasedExtensionFactory is the one
// Hecate uses.
type ExtensionFactory interface {
	Launch() (Extension, error)
}
