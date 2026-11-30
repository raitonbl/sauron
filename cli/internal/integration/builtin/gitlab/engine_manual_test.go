package gitlab

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
)

// expectManualJobs makes the GraphQL manual jobs query of pipeline #12 answer body,
// decoded as GitLab's JSON would be.
func expectManualJobs(tc *mockedGitLab, body string, err error) {
	want := gl.GraphQLQuery{
		Query:     manualJobsQuery,
		Variables: map[string]any{"project": testProject.PathWithNamespace, "pipeline": "12"},
	}
	call := tc.graphQL.On("Do", want, mock.Anything, mock.Anything).Maybe()
	if err != nil {
		call.Return((*gl.Response)(nil), err)
		return
	}
	call.Run(func(args mock.Arguments) {
		if err := json.Unmarshal([]byte(body), args.Get(1)); err != nil {
			panic(err)
		}
	}).Return(&gl.Response{}, nil)
}

func TestEngineManualJobs(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		err     error
		want    map[string]bool
		wantErr error
		wantMsg string
	}{
		{
			name: "jobs and whether they are manual",
			body: `{"data":{"project":{"pipeline":{"jobs":{"nodes":[{"name":"build","manualJob":false},{"name":"deploy","manualJob":true}]}}}}}`,
			want: map[string]bool{"build": false, "deploy": true},
		},
		{name: "GitLab cannot be reached", err: errBoom, wantErr: errBoom},
		{name: "the query fails", body: `{"errors":[{"message":"bad field"},{"message":"bad arg"}]}`, wantErr: errGraphQL, wantMsg: "bad field; bad arg"},
		{name: "no such pipeline", body: `{"data":{"project":{"pipeline":null}}}`, wantErr: gl.ErrNotFound},
		{name: "no such project", body: `{"data":{"project":null}}`, wantErr: gl.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newWorkflowEngine(t)
			expectManualJobs(tc, tt.body, tt.err)

			// Act
			got, err := api.manualJobs(t.Context(), testProject, 12)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}
