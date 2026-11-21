package gitlab

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	gltest "gitlab.com/gitlab-org/api/client-go/testing"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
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

func TestGitlabAPIListJobsReadsEveryPage(t *testing.T) {
	// Arrange
	api, tc := newWorkflowAPI(t)
	build, test := &gl.Job{ID: 1, Name: "build"}, &gl.Job{ID: 2, Name: "test"}
	gomock.InOrder(
		tc.MockJobs.EXPECT().
			ListPipelineJobs(testProject.ID, testPipeline, &gl.ListJobsOptions{ListOptions: gl.ListOptions{PerPage: 100, Page: 1}, IncludeRetried: gl.Ptr(false)}, gomock.Any()).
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

func TestGitlabAPIAwaitJobsWaitsForTheJob(t *testing.T) {
	tests := []struct {
		name    string
		polls   [][]*gl.Job
		wantErr error
	}{
		{name: "the job appears", polls: [][]*gl.Job{{}, {{Name: "build", Status: "created"}}}},
		{name: "the job never appears", polls: [][]*gl.Job{{{Name: "lint"}}}, wantErr: watch.ErrExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowAPI(t)
				expectJobs(tc, tt.polls...)

				// Act
				err := api.awaitJobs(ctx, "build", func([]*gl.Job) (string, bool, error) { return "", true, nil })

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.ErrorContains(t, err, `no job "build" yet`)
				}
			})
		})
	}
}

func TestFinished(t *testing.T) {
	tests := []struct {
		native   string
		wantDone bool
		wantErr  error
	}{
		{"running", false, nil},
		{"pending", false, nil},
		{"success", true, nil},
		{"failed", true, nil},
		{"skipped", true, nil},
		{"manual", false, workflow.ErrUnexpectedStatus},
		{"waiting_for_callback", false, ErrNoEquivalentStatus},
	}
	for _, tt := range tests {
		t.Run(tt.native, func(t *testing.T) {
			// Arrange
			native := tt.native

			// Act
			done, err := finished("job build", native)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantDone, done)
		})
	}
}
