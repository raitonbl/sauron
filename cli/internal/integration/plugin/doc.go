// Package plugin is Hecate's side of the plugins that run out of process over
// HashiCorp go-plugin, as internal/integration/builtin holds the providers that run in
// process; the engine relies on both. The plugin's side is public, in pkg/;
// pkg/plugin is imported here as pluginapi.
//
// GrpcBasedExtensionFactory is the factory of an extension plugin binary: New starts it
// with none of Hecate's environment, shakes hands with pkg/plugin's Handshake, and calls
// its Configure RPC before handing back the Extension, a client whose Execute invokes
// the operation at a Request's Method and whose Close stops the process.
package plugin
