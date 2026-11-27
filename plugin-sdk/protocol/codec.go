package protocol

import (
	"github.com/delfimarime/sauron/plugin-sdk/internal/wire"
	"github.com/delfimarime/sauron/plugin-sdk/protocol/extensionpb"
)

// Request and Response are the ones package extension hands an operation.
type (
	Request  = wire.Request
	Response = wire.Response
)

// EncodeRequest is req's wire form, the host's half of the codec; Method is not part of
// it, it is the path the request is sent to. Its values and arguments must be
// placeholders' values.
func EncodeRequest(req Request) (*extensionpb.OperationRequest, error) {
	return wire.EncodeRequest(req)
}

// DecodeResponse is the Response resp carries, the host's half of the codec. A change
// with no known action fails.
func DecodeResponse(resp *extensionpb.OperationResponse) (Response, error) {
	return wire.DecodeResponse(resp)
}

// Schema is the one package extension declares a Factory's settings with.
type Schema = wire.Schema

// DecodeSchema is the schema a CapabilitiesResponse carries, the host's half of its
// codec. It refuses a schema the SDK's Serve would refuse, since a plugin may be written
// in another language.
func DecodeSchema(in map[string]*extensionpb.Attribute) (Schema, error) {
	return wire.DecodeSchema(in)
}
