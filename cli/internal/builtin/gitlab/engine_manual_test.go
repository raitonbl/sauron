package gitlab

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"
)

// expectManualJobs makes the GraphQL manual jobs query of pipeline #12 answer body,
// decoded as GitLab's JSON would be.
func expectManualJobs(tc *gltest.TestClient, body string, err error) {
	want := gl.GraphQLQuery{
		Query:     manualJobsQuery,
		Variables: map[string]any{"project": testProject.PathWithNamespace, "pipeline": "12"},
	}
	tc.MockGraphQL.EXPECT().
		Do(want, gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ gl.GraphQLQuery, resp any, _ ...gl.RequestOptionFunc) (*gl.Response, error) {
			if err != nil {
				return nil, err
			}
			return &gl.Response{}, json.Unmarshal([]byte(body), resp)
		}).
		AnyTimes()
}

func TestEngineManualJobs(t *testing.T) {
	errDown := errors.New("connection refused")
	tests := []struct {
		name        string
		body        string
		err         error
		want        map[string]bool
		wantErr     error
		wantMessage string
	}{
		{
			name: "jobs and whether they are manual",
			body: `{"data":{"project":{"pipeline":{"jobs":{"nodes":[{"name":"build","manualJob":false},{"name":"deploy","manualJob":true}]}}}}}`,
			want: map[string]bool{"build": false, "deploy": true},
		},
		{name: "GitLab cannot be reached", err: errDown, wantErr: errDown},
		{name: "the query fails", body: `{"errors":[{"message":"bad field"},{"message":"bad arg"}]}`, wantErr: ErrGraphQL, wantMessage: "bad field; bad arg"},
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
			if tt.wantMessage != "" {
				require.ErrorContains(t, err, tt.wantMessage)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}
