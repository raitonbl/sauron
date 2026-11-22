// Package protocol is what Hecate and a plugin agree on: the handshake, the generated
// gRPC code (extensionpb, from api/hecate/extension/v1), the propagator of trace
// context, and the host's half of the codec of an operation's request and response
// (EncodeRequest, DecodeResponse).
//
// A plugin author works through package extension, which serves the plugin's half.
package protocol
