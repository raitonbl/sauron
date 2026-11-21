// Package extension is the contract of the extensions that extend the vocabulary with
// side-effect checks: an image pushed, a package published, an analysis recorded.
//
// It holds what an extension's side uses: the contract (Factory, Extension and their
// types, SettingError), Serve and its go-plugin glue (GRPCPlugin), the wire codec
// (EncodeInput, DecodeInput) and the generated gRPC code (extensionpb, from
// cli/api/hecate/extension/v1). Hecate's side, the factory that starts a plugin binary
// and the client, is internal (internal/integration/plugin).
//
// An external extension is configured the way Terraform configures a provider:
//
//   - a plugin's main calls Serve with its Factory;
//   - Hecate starts the binary and calls the Configure RPC with the extension's
//     settings, which calls that Factory. Settings it rejects come back as diagnostics,
//     which Hecate turns back into the errors the Factory returned (SettingError names
//     the setting);
//   - Capabilities and Execute are then calls to the Extension the Factory built.
package extension
