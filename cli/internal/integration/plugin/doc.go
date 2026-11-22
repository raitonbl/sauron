// Package plugin is Sauron's side of the plugins that run out of process over
// HashiCorp go-plugin, as internal/integration/builtin holds the providers that run in
// process; the engine relies on both. The plugin's side is public, in the plugin-sdk
// module.
//
// Each declared plugin goes through two stages. Launch (GrpcBasedExtensionFactory)
// starts the binary with none of Sauron's environment and shakes hands with
// protocol.Handshake; the GrpcRegistry then reads its sentences (Capabilities), with no
// settings. Configure sends the settings and the trace relay's broker ID; only a graph
// built with WithConfigure does it, since only Execute, which invokes the operation at
// a Request's Method, needs it. Close stops the process either way.
package plugin
