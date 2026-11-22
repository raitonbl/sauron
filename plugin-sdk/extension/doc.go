// Package extension is the contract of the extensions that extend the vocabulary with
// side-effect checks: an image pushed, a package published, an analysis recorded.
//
// It holds what an extension's side uses: the contract (Factory, Extension, Operation,
// Capability, the Request, Response and Values an operation works with, SettingError),
// Serve with WithService, and HTTPClient, the HTTP client that propagates traces. What
// Hecate and the plugin agree on, the handshake, the generated gRPC code and the host's
// half of the codec, is in package protocol. Hecate's side, the factory that starts a
// plugin binary and the client, is internal to Hecate (internal/integration/plugin).
//
// An external extension is configured the way Terraform configures a provider:
//
//   - a plugin's main calls Serve with its Factory and a WithService per service of
//     operations; Serve refuses a capability whose operation cannot take its
//     sentence's values;
//   - Hecate starts the binary and calls the Capabilities RPC, which answers with the
//     Factory's Capabilities, before any settings;
//   - only to run scenarios, Hecate then calls the Configure RPC with the extension's
//     settings, which calls the Factory's New. Settings it rejects come back as
//     diagnostics, which Hecate turns back into the errors the Factory returned
//     (SettingError names the setting). The operations answer FailedPrecondition until
//     Configure succeeds.
//
// Every operation has the same signature, Operation, so Hecate needs no routing: a
// Capability names its operation by full gRPC path, Hecate invokes that path with an
// OperationRequest, and gRPC delivers it to the method. WithService serves a type's
// operations by reflection; a plugin in another language declares them in its own
// .proto with the shared OperationRequest and OperationResponse.
package extension
