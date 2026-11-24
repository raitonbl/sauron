package plugin

import (
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

type sharedState interface {
	step.Values
	step.Files
	GitRef() (step.GitRef, bool)
	Workflow() (step.Workflow, bool)
}

type extensionFactory interface {
	Launch() (pluginExtension, error)
}
