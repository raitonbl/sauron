package plugin

import (
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// Shared is what a plugin's sentence reads and writes of its scenario's State.
type Shared interface {
	step.Values
	step.Files
	GitRef() (step.GitRef, bool)
	Workflow() (step.Workflow, bool)
}

// ExtensionFactory launches an extension plugin; GrpcBasedExtensionFactory is the one
// Sauron uses.
type ExtensionFactory interface {
	Launch() (Extension, error)
}
