package plugin

import (
	"context"

	"github.com/cucumber/godog"

	"github.com/delfimarime/hecate/cli/pkg/extension"
)

type Registry interface {
	BindTo(*godog.ScenarioContext)
}

// ExtensionFactory starts an extension plugin; GrpcBasedExtensionFactory is the one
// Hecate uses.
type ExtensionFactory interface {
	New(context.Context, extension.Configuration) (Extension, error)
}
