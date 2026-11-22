package extension

import (
	"context"
	"io"

	"github.com/delfimarime/hecate/plugin-sdk/internal/wire"
	"github.com/delfimarime/hecate/plugin-sdk/step/expression"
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
	Capabilities(ctx context.Context) ([]Capability, error)
}

// Operation is the signature of every operation: one evaluation of a sentence.
type Operation func(context.Context, Request) (Response, error)

// Capability is a sentence the extension checks, and the operation that checks it.
type Capability struct {
	// Expression declares the sentence in the placeholder notation of the
	// specification's Language reference, such as
	// expression.MustParse(`the image {string} should exist in registry {string}`). Each
	// placeholder's value reaches the operation filled in and of its placeholder's type.
	Expression expression.Expression
	// Operation is the operation's full gRPC path, such as
	// "/acme.registry.v1.RegistryService/ImageShouldExist".
	Operation string
	// Description says what the sentence checks, in a sentence or two.
	Description string
	// Example is a step that matches Expression, as written in a scenario without its
	// keyword, a block's colon included.
	Example string
}

// What an operation receives, its step's Input and the sentence's values, and returns.
type (
	Input    = wire.Input
	Request  = wire.Request
	Response = wire.Response
)
