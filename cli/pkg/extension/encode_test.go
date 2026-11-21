package extension

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

func TestEncodeRequest(t *testing.T) {
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	const path = "/acme.registry.v1.RegistryService/ImageShouldExist"
	tests := []struct {
		name    string
		req     Request
		want    Request
		wantErr bool
	}{
		{
			name: "input and arguments round-trip; the method is the path",
			req:  Request{Method: "ignored", Arguments: []any{"x:1.0", 3}, Input: Input{Values: map[string]any{"tag": "1.0"}, Configuration: map[string]any{"registry": "nexus"}, GitRef: &plugin.GitRef{Branch: "main", SHA: "abc", MergeRequest: 7, Event: plugin.EventPush, At: at}}},
			want: Request{Method: path, Arguments: []any{"x:1.0", float64(3)}, Input: Input{Values: map[string]any{"tag": "1.0"}, Configuration: map[string]any{"registry": "nexus"}, GitRef: &plugin.GitRef{Branch: "main", SHA: "abc", MergeRequest: 7, Event: plugin.EventPush, At: at}}},
		},
		{
			name: "nothing yet",
			req:  Request{},
			want: Request{Method: path, Arguments: []any{}, Input: Input{Values: map[string]any{}, Configuration: map[string]any{}}},
		},
		{name: "arguments that are not JSON", req: Request{Arguments: []any{make(chan int)}}, wantErr: true},
		{name: "values that are not JSON", req: Request{Input: Input{Values: map[string]any{"ch": make(chan int)}}}, wantErr: true},
		{name: "configuration that is not JSON", req: Request{Input: Input{Configuration: map[string]any{"ch": make(chan int)}}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := tt.req

			// Act
			got, err := EncodeRequest(req)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, DecodeRequest(path, got))
		})
	}
}

func TestEncodeResponse(t *testing.T) {
	tests := []struct {
		name    string
		resp    Response
		want    Response
		wantErr bool
	}{
		{
			name: "a check that holds",
			resp: Response{Input: Input{Values: map[string]any{"digest": "sha256:1"}}},
			want: Response{Input: Input{Values: map[string]any{"digest": "sha256:1"}, Configuration: map[string]any{}}},
		},
		{
			name: "a check that fails",
			resp: Response{Error: errors.New("no such image")},
			want: Response{Input: Input{Values: map[string]any{}, Configuration: map[string]any{}}, Error: errors.New("no such image")},
		},
		{name: "values that are not JSON", resp: Response{Input: Input{Values: map[string]any{"ch": make(chan int)}}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			resp := tt.resp

			// Act
			got, err := EncodeResponse(resp)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, DecodeResponse(got))
		})
	}
}
