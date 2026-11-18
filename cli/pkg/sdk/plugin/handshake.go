// Package plugin holds what an external plugin and Hecate share over HashiCorp
// go-plugin: the handshake, the plugin kinds and, to come, the gRPC services and their
// clients and servers for pkg/sdk/workflow and pkg/sdk/extension.
package plugin

import goplugin "github.com/hashicorp/go-plugin"

// Kind is what a plugin binary serves.
type Kind string

const (
	KindWorkflow  Kind = "workflow"
	KindExtension Kind = "extension"
)

// Handshake is the configuration both sides must agree on before Hecate dispenses a
// plugin. ProtocolVersion changes with any incompatible change to the gRPC contract.
var Handshake = goplugin.HandshakeConfig{
	ProtocolVersion:  1,
	MagicCookieKey:   "HECATE_PLUGIN",
	MagicCookieValue: "hecate",
}
