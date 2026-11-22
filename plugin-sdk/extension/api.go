package extension

import (
	"context"
	"io"

	"github.com/delfimarime/hecate/plugin-sdk/scenario"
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
	// Pattern declares the sentence in the placeholder notation of the specification's
	// Language reference, such as `the image {string} should exist in registry {string}`.
	// Each placeholder's value reaches the operation filled in and of its placeholder's
	// type.
	Pattern string
	// Operation is the operation's full gRPC path, such as
	// "/acme.registry.v1.RegistryService/ImageShouldExist".
	Operation string
}

// Input is what an operation sees of its scenario.
type Input struct {
	// Values are the scenario's shared values. Changes made through them come back to
	// Hecate with the response and are applied before the step ends.
	Values *Values
	// GitRef is nil before the repository recorded any.
	GitRef *scenario.GitRef
	// Workflow is nil before an action started or caused one.
	Workflow *scenario.Workflow
}

type Request struct {
	Input
	// Method is the operation's full gRPC path.
	Method string
	// Arguments are the sentence's values, one per placeholder in order, then its block,
	// each of its placeholder's type: a string, an int64, a float64, a bool, a
	// time.Duration, a time.Time, a Date, a Size, a Table, a DocString, or a list of
	// them ([]any once decoded).
	Arguments []any
}

type Response struct {
	Error error
	// Changes are what the operation did to the shared values, in order. The kit fills
	// them from the request's Values; Hecate applies them.
	Changes []Change
}

// Action is what a Change does.
type Action int

const (
	ActionSet Action = iota + 1
	ActionUnset
)

// Change is one change to the shared values. Value is unset for ActionUnset.
type Change struct {
	Key    string
	Value  any
	Action Action
}
