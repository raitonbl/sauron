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
	Settings map[string]any
}

// Extension is what a Factory builds. Besides these methods it has its operations:
// methods of the Operation signature, served as RPCs by the services WithService
// declares.
type Extension interface {
	io.Closer
	// Capabilities returns the sentences the extension checks, each naming the full
	// path of the operation that checks it.
	Capabilities(ctx context.Context) ([]Expression, error)
}

// Operation is the signature of every operation: one evaluation of a sentence.
type Operation func(context.Context, Request) (Response, error)

type Expression struct {
	Pattern string
	// Operation is the operation's full gRPC path, such as
	// "/acme.registry.v1.RegistryService/ImageShouldExist".
	Operation string
}

type Input struct {
	Values        map[string]any
	Configuration map[string]any
	GitRef        *plugin.GitRef
}

type Request struct {
	Input
	// Method is the operation's full gRPC path.
	Method string
	// Arguments are the sentence's arguments, its capture groups in order; JSON values
	// only.
	Arguments []any
}

type Response struct {
	Input
	Error error
}
