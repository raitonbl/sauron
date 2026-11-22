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
	ProtocolVersion:  2,
	MagicCookieValue: "hecate",
	MagicCookieKey:   "HECATE_PLUGIN",
}
