package protocol

import goplugin "github.com/hashicorp/go-plugin"

// Kind is what a plugin binary serves.
type Kind string

const KindExtension Kind = "extension"

// Handshake is the configuration both sides must agree on before Sauron dispenses a
// plugin. ProtocolVersion changes with any incompatible change to the gRPC contract.
var Handshake = goplugin.HandshakeConfig{
	ProtocolVersion:  4,
	MagicCookieValue: "sauron",
	MagicCookieKey:   "SAURON_PLUGIN",
}
