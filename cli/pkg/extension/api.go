package extension

import (
	"context"
	"io"

	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

// Factory configures an Extension. A plugin author implements it and hands it to
// Serve; Hecate's own Factory for a plugin binary starts the process and sends it the
// Configuration over the Configure RPC, which calls this one, as Terraform configures a
// provider.
type Factory interface {
	New(context.Context, Configuration) (Extension, error)
}

// Configuration is what an extension is configured with.
type Configuration struct {
	// Settings are the extension's settings from the CLI configuration, JSON values only.
	Settings map[string]any
}

type Extension interface {
	io.Closer
	Execute(context.Context, Request) (Response, error)
	Capabilities(ctx context.Context) ([]Expression, error)
}

type Expression struct {
	Pattern   string
	Operation string
}

type Input struct {
	Values        map[string]any
	Configuration map[string]any
	GitRef        *plugin.GitRef
}

type Request struct {
	Input
	Method string
}

type Response struct {
	Input
	Error error
}
