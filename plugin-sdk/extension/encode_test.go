package extension

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/plugin-sdk/extension/extensionpb"
	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

func TestEncodeRequest(t *testing.T) {
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	const path = "/acme.registry.v1.RegistryService/ImageShouldExist"
	ref := &scenario.GitRef{Branch: "main", SHA: "abc", MergeRequest: scenario.MergeRequest{ID: 7, URL: "https://git/mr/7"}, Event: scenario.EventPush, At: at}
	workflow := &scenario.Workflow{ID: "42", URL: "https://ci/42"}
	tests := []struct {
		name    string
		req     Request
		want    Request
		wantErr bool
	}{
		{
			name: "input and arguments round-trip; the method is the path",
			req: Request{Method: "ignored", Arguments: []any{"x:1.0", 3}, Input: Input{
				Values: NewValues(map[string]any{"tag": "1.0", "limit": 5 * time.Minute}), GitRef: ref, Workflow: workflow,
			}},
			want: Request{Method: path, Arguments: []any{"x:1.0", int64(3)}, Input: Input{
				Values: NewValues(map[string]any{"tag": "1.0", "limit": 5 * time.Minute}), GitRef: ref, Workflow: workflow,
			}},
		},
		{
			name: "a Git ref without a merge request",
			req:  Request{Input: Input{GitRef: &scenario.GitRef{Branch: "main"}}},
			want: Request{Method: path, Input: Input{Values: NewValues(map[string]any{}), GitRef: &scenario.GitRef{Branch: "main"}}},
		},
		{
			name: "nothing yet",
			req:  Request{},
			want: Request{Method: path, Input: Input{Values: NewValues(map[string]any{})}},
		},
		{name: "an argument that is no placeholder's value", req: Request{Arguments: []any{make(chan int)}}, wantErr: true},
		{name: "a value that is no placeholder's value", req: Request{Input: Input{Values: NewValues(map[string]any{"ch": make(chan int)})}}, wantErr: true},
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
		wantErr string
	}{
		{
			name: "a check that holds, with its changes in order",
			resp: Response{Changes: []Change{
				{Key: "digest", Value: "sha256:1", Action: ActionSet},
				{Key: "limit", Value: time.Minute, Action: ActionSet},
				{Key: "tag", Action: ActionUnset},
			}},
			want: Response{Changes: []Change{
				{Key: "digest", Value: "sha256:1", Action: ActionSet},
				{Key: "limit", Value: time.Minute, Action: ActionSet},
				{Key: "tag", Action: ActionUnset},
			}},
		},
		{
			name: "a check that fails",
			resp: Response{Error: errors.New("no such image")},
			want: Response{Error: errors.New("no such image")},
		},
		{name: "a value that is no placeholder's value", resp: Response{Changes: []Change{{Key: "ch", Value: make(chan int), Action: ActionSet}}}, wantErr: `change 0 ("ch")`},
		{name: "a change with no action", resp: Response{Changes: []Change{{Key: "x"}}}, wantErr: "no action"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			resp := tt.resp

			// Act
			got, err := EncodeResponse(resp)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			decoded, err := DecodeResponse(got)
			require.NoError(t, err)
			assert.Equal(t, tt.want, decoded)
		})
	}
}

func TestDecodeResponseRefusesAnUnknownAction(t *testing.T) {
	// Arrange
	resp := &extensionpb.OperationResponse{Changes: []*extensionpb.ValueChange{{Key: "x"}}}

	// Act
	_, err := DecodeResponse(resp)

	// Assert
	assert.ErrorContains(t, err, `change 0 ("x"): unknown action`)
}
