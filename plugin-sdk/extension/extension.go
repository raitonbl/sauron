package extension

import (
	"context"
	"io"

	"github.com/delfimarime/sauron/plugin-sdk/internal/wire"
	"github.com/delfimarime/sauron/plugin-sdk/step/expression"
)

// Factory declares an extension's sentences, its metadata and the schema of its
// settings, and configures its Extension. A plugin author implements it and hands it to
// Serve. Sauron reads Capabilities, Metadata and Schema right after it starts the
// plugin, before any settings,
// and sends the Configuration over the Configure RPC, which calls New, only to run
// scenarios: as Terraform configures a provider.
type Factory interface {
	// Capabilities returns the sentences the extension checks, each naming the full
	// path of the operation that checks it. They are the same whatever the settings.
	Capabilities() []Capability
	// Metadata is static, like Capabilities. Serve refuses one without a name or a
	// version.
	Metadata() Metadata
	// Schema is static, like Capabilities. Serve refuses one that breaks the rules of
	// Schema and Attribute.
	Schema() Schema
	New(context.Context, Configuration) (Extension, error)
}

// Configuration is what an extension is configured with.
type Configuration struct {
	// Settings were checked by Sauron against the Factory's Schema, each of its
	// attribute's Go type; an absent optional attribute is absent. New may still refuse
	// them with a SettingError.
	Settings map[string]any
}

// Extension is what a Factory builds. Besides Close it has its operations: methods of
// the Operation signature, served as RPCs by the services WithService declares.
type Extension interface {
	io.Closer
}

// Operation is the signature of every operation: one evaluation of a sentence.
type Operation func(context.Context, Request) (Response, error)

// Capability is a sentence the extension checks, and the operation that checks it.
type Capability struct {
	// Expression declares the sentence in the placeholder notation of the
	// specification's Language reference, such as
	// expression.MustParse(`the image "{string}" should exist in registry "{string}"`). Each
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
