package gitlab

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"
)

// expectJobs makes each listing of testPipeline's jobs return the next poll, then the
// last one again.
func expectJobs(tc *gltest.TestClient, polls ...[]*gl.Job) {
	n := 0
	tc.MockJobs.EXPECT().
		ListPipelineJobs(testProject.ID, testPipeline, gomock.Any(), gomock.Any()).
		DoAndReturn(func(any, int64, *gl.ListJobsOptions, ...gl.RequestOptionFunc) ([]*gl.Job, *gl.Response, error) {
			jobs := polls[min(n, len(polls)-1)]
			n++
			return jobs, &gl.Response{}, nil
		}).
		AnyTimes()
}

func TestMatchesRef(t *testing.T) {
	tests := []struct {
		ref, name string
		want      bool
	}{
		{"unit-test", "unit-test", true},
		{"unit-test", "unit-test: [linux, 18]", true},
		{"unit-test", "unit-test-e2e", false},
		{"unit-test", "unit", false},
		{"unit-test[linux, 18]", "unit-test: [linux, 18]", true},
		{"unit-test[linux, 18]", "unit-test: [linux, 20]", false},
		{"unit-test[linux, 18]", "unit-test", false},
	}
	for _, tt := range tests {
		t.Run(tt.ref+" names "+tt.name, func(t *testing.T) {
			// Arrange
			ref, name := tt.ref, tt.name

			// Act
			got := matchesRef(ref, name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEngineListJobsReadsEveryPage(t *testing.T) {
	// Arrange
	api, tc := newWorkflowEngine(t)
	build, test := &gl.Job{ID: 1, Name: "build"}, &gl.Job{ID: 2, Name: "test"}
	gomock.InOrder(
		tc.MockJobs.EXPECT().
			ListPipelineJobs(testProject.ID, testPipeline, &gl.ListJobsOptions{PerPage: 100, Page: 1, IncludeRetried: new(false)}, gomock.Any()).
			Return([]*gl.Job{build}, &gl.Response{NextPage: 2}, nil),
		tc.MockJobs.EXPECT().
			ListPipelineJobs(testProject.ID, testPipeline, gomock.Any(), gomock.Any()).
			Return([]*gl.Job{test}, &gl.Response{}, nil),
	)

	// Act
	got, err := api.listJobs(t.Context(), testProject, testPipeline)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []*gl.Job{build, test}, got)
}
