package wire

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/protocol/extensionpb"
	"github.com/raitonbl/sauron/plugin-sdk/step"
)

func TestEncodeRequest(t *testing.T) {
	at := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	const path = "/acme.registry.v1.RegistryService/ImageShouldExist"
	ref := &step.GitRef{Branch: "main", SHA: "abc", MergeRequest: step.MergeRequest{ID: 7, URL: "https://git/mr/7"}, Event: step.EventPush, At: at}
	workflow := &step.Workflow{ID: "42", URL: "https://ci/42", IID: 7}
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
				Files: NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"}),
			}},
			want: Request{Method: path, Arguments: []any{"x:1.0", int64(3)}, Input: Input{
				Values: NewValues(map[string]any{"tag": "1.0", "limit": 5 * time.Minute}), GitRef: ref, Workflow: workflow,
				Files: NewFiles("/tmp/s", map[string]string{"report": "/tmp/s/report.json"}),
			}},
		},
		{
			name: "a Git ref without a merge request",
			req:  Request{Input: Input{GitRef: &step.GitRef{Branch: "main"}}},
			want: Request{Method: path, Input: Input{Values: NewValues(map[string]any{}), GitRef: &step.GitRef{Branch: "main"}, Files: NewFiles("", map[string]string{})}},
		},
		{
			name: "nothing yet",
			req:  Request{},
			want: Request{Method: path, Input: Input{Values: NewValues(map[string]any{}), Files: NewFiles("", map[string]string{})}},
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
		values  *Values
		files   *Files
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
		{
			name: "a check that fails on a mismatch",
			resp: Response{Error: &step.MismatchError{Expected: "SUCCEEDED", Actual: "FAILED", Err: errors.New("job deploy failed")}},
			want: Response{Error: &step.MismatchError{Expected: "SUCCEEDED", Actual: "FAILED", Err: errors.New("job deploy failed")}},
		},
		{
			name: "a mismatch without a reason",
			resp: Response{Error: &step.MismatchError{Expected: "SUCCEEDED", Actual: "FAILED"}},
			want: Response{Error: &step.MismatchError{Expected: "SUCCEEDED", Actual: "FAILED", Err: errors.New("expected SUCCEEDED, got FAILED")}},
		},
		{
			name:   "the changes made through the request's values come first",
			values: changed(t, NewValues(map[string]any{"tag": "1.0"})),
			resp:   Response{Changes: []Change{{Key: "limit", Value: time.Minute, Action: ActionSet}}},
			want: Response{Changes: []Change{
				{Key: "digest", Value: "sha256:1", Action: ActionSet},
				{Key: "tag", Action: ActionUnset},
				{Key: "limit", Value: time.Minute, Action: ActionSet},
			}},
		},
		{name: "a value that is no placeholder's value", resp: Response{Changes: []Change{{Key: "ch", Value: make(chan int), Action: ActionSet}}}, wantErr: `change 0 ("ch")`},
		{name: "a change with no action", resp: Response{Changes: []Change{{Key: "x"}}}, wantErr: "no action"},
		{
			name:  "the file changes made through the request's files come first",
			files: changedFiles(t, NewFiles("/tmp/s", map[string]string{"old": "/tmp/s/old.txt"})),
			resp:  Response{FileChanges: []FileChange{{Name: "log", Path: "/tmp/s/log.txt", Action: ActionSet}}},
			want: Response{FileChanges: []FileChange{
				{Name: "report", Path: "/tmp/s/report.json", Action: ActionSet},
				{Name: "old", Action: ActionUnset},
				{Name: "log", Path: "/tmp/s/log.txt", Action: ActionSet},
			}},
		},
		{name: "a file change with no action", resp: Response{FileChanges: []FileChange{{Name: "x"}}}, wantErr: `file change 0 ("x"): no action`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := Request{Input: Input{Values: tt.values, Files: tt.files}}

			// Act
			got, err := EncodeResponse(req, tt.resp)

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

// changedFiles sets report and unsets old through f, as an operation does.
func changedFiles(t *testing.T, f *Files) *Files {
	t.Helper()
	require.NoError(t, f.SetFile("report", "report.json"))
	require.NoError(t, f.UnsetFile("old"))
	return f
}

// changed sets digest and unsets tag through v, as an operation does.
func changed(t *testing.T, v *Values) *Values {
	t.Helper()
	require.NoError(t, v.Set("digest", "sha256:1"))
	require.NoError(t, v.Unset("tag"))
	return v
}

func TestDecodeResponseRefusesAnUnknownAction(t *testing.T) {
	// Arrange
	resp := &extensionpb.OperationResponse{Changes: []*extensionpb.ValueChange{{Key: "x"}}}

	// Act
	_, err := DecodeResponse(resp)

	// Assert
	assert.ErrorContains(t, err, `change 0 ("x"): unknown action`)
}

func TestDecodeResponseRefusesAnUnknownFileAction(t *testing.T) {
	// Arrange
	resp := &extensionpb.OperationResponse{FileChanges: []*extensionpb.FileChange{{Name: "x"}}}

	// Act
	_, err := DecodeResponse(resp)

	// Assert
	assert.ErrorContains(t, err, `file change 0 ("x"): unknown action`)
}
