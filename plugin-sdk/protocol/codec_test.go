package protocol

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/raitonbl/sauron/plugin-sdk/internal/wire"
	"github.com/raitonbl/sauron/plugin-sdk/protocol/extensionpb"
	"github.com/raitonbl/sauron/plugin-sdk/step"
)

func TestEncodeRequest(t *testing.T) {
	tests := []struct {
		name    string
		req     Request
		want    *extensionpb.OperationRequest
		wantErr bool
	}{
		{
			name: "the arguments; the method is the path, not the message",
			req:  Request{Method: "/acme.v1.Registry/ImageShouldExist", Arguments: []any{"x:1.0"}},
			want: &extensionpb.OperationRequest{
				Input:     &extensionpb.Input{},
				Arguments: []*extensionpb.Argument{{Value: &extensionpb.Argument_Text{Text: "x:1.0"}}},
			},
		},
		{name: "an argument that is no placeholder's value", req: Request{Arguments: []any{make(chan int)}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := EncodeRequest(tt.req)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.True(t, proto.Equal(tt.want, got), "got %v", got)
		})
	}
}

func TestDecodeResponse(t *testing.T) {
	tests := []struct {
		name    string
		resp    *extensionpb.OperationResponse
		want    Response
		wantErr bool
	}{
		{name: "a check that fails", resp: &extensionpb.OperationResponse{Error: "no such image"}, want: Response{Error: errors.New("no such image")}},
		{name: "a check that fails on a mismatch", resp: &extensionpb.OperationResponse{Error: "job deploy failed", Expected: "SUCCEEDED", Actual: "FAILED"}, want: Response{Error: &step.MismatchError{Expected: "SUCCEEDED", Actual: "FAILED", Err: errors.New("job deploy failed")}}},
		{name: "a change with no known action", resp: &extensionpb.OperationResponse{Changes: []*extensionpb.ValueChange{{Key: "x"}}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := DecodeResponse(tt.resp)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDecodeSchema(t *testing.T) {
	tests := []struct {
		name    string
		in      map[string]*extensionpb.Attribute
		want    Schema
		wantErr string
	}{
		{
			name: "a plugin's schema",
			in: map[string]*extensionpb.Attribute{"auth": {Type: extensionpb.Attribute_TYPE_OBJECT, Required: true, Attributes: map[string]*extensionpb.Attribute{
				"token": {Type: extensionpb.Attribute_TYPE_STRING, Sensitive: true, Description: "The API token."},
			}}},
			want: Schema{"auth": {Type: wire.TypeObject, Required: true, Attributes: Schema{
				"token": {Type: wire.TypeString, Sensitive: true, Description: "The API token."},
			}}},
		},
		{name: "no settings"},
		{
			name:    "a schema the SDK would refuse, from a plugin written in another language",
			in:      map[string]*extensionpb.Attribute{"hosts": {Type: extensionpb.Attribute_TYPE_STRING_LIST, Sensitive: true}},
			wantErr: `schema: attribute "hosts": a list of strings cannot be sensitive`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := DecodeSchema(tt.in)

			// Assert
			if tt.wantErr != "" {
				require.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
