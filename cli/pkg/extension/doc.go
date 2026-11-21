// Package extension is the contract of the extensions that extend the vocabulary with
// side-effect checks: an image pushed, a package published, an analysis recorded.
//
// It holds what an extension's side uses: the contract (Factory, Extension, Operation
// and their types, SettingError), Serve with WithService and its go-plugin glue
// (GRPCPlugin), the wire codec (EncodeRequest, DecodeRequest, EncodeResponse,
// DecodeResponse) and the generated gRPC code (extensionpb, from
// cli/api/hecate/extension/v1). Hecate's side, the factory that starts a plugin binary
// and the client, is internal (internal/integration/plugin).
//
// An external extension is configured the way Terraform configures a provider:
//
//   - a plugin's main calls Serve with its Factory and a WithService per service of
//     operations;
//   - Hecate starts the binary and calls the Configure RPC with the extension's
//     settings, which calls that Factory. Settings it rejects come back as diagnostics,
//     which Hecate turns back into the errors the Factory returned (SettingError names
//     the setting);
//   - Capabilities is then a call to the Extension the Factory built.
//
// Every operation has the same signature, Operation, so Hecate needs no routing: an
// Expression names its operation by full gRPC path, Hecate invokes that path with an
// OperationRequest, and gRPC delivers it to the method. WithService serves a type's
// operations by reflection; a plugin in another language declares them in its own
// .proto with the shared OperationRequest and OperationResponse.
package extension
