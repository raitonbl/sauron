// Package protocol is what Sauron and a plugin agree on: the handshake, the generated
// gRPC code (extensionpb, from api/sauron/extension/v1), the propagator of trace
// context, and the host's half of the codec: an operation's request and response
// (EncodeRequest, DecodeResponse) and a plugin's settings schema (DecodeSchema).
//
// A plugin author works through package extension, which serves the plugin's half.
package protocol
