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

// expectPipeline makes each read of testPipeline return the next poll, then the last
// one again.
func expectPipeline(tc *gltest.TestClient, polls ...*gl.Pipeline) {
	n := 0
	tc.MockPipelines.EXPECT().
		GetPipeline(testProject.ID, testPipeline, gomock.Any()).
		DoAndReturn(func(any, int64, ...gl.RequestOptionFunc) (*gl.Pipeline, *gl.Response, error) {
			p := polls[min(n, len(polls)-1)]
			n++
			return p, &gl.Response{}, nil
		}).
		AnyTimes()
}

func TestGitlabAPIWorkflowStatusShouldBe(t *testing.T) {
	tests := []struct {
		name        string
		status      string
		polls       []string
		wantErr     error
		wantMessage string
	}{
		{name: "the workflow reaches the status", status: "SUCCEEDED", polls: []string{"pending", "running", "success"}},
		{name: "a status that is not final, once seen", status: "RUNNING", polls: []string{"created", "running"}},
		{name: "another final status", status: "SUCCEEDED", polls: []string{"running", "failed"}, wantErr: workflow.ErrUnexpectedStatus},
		{name: "a blocking manual job", status: "SUCCEEDED", polls: []string{"manual"}, wantErr: workflow.ErrUnexpectedStatus},
		{name: "a status with no equivalent", status: "SUCCEEDED", polls: []string{"waiting_for_callback"}, wantErr: ErrNoEquivalentStatus},
		{name: "the timeout passes", status: "SUCCEEDED", polls: []string{"running"}, wantErr: watch.ErrExpired, wantMessage: "the workflow is RUNNING"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowAPI(t)
				polls := make([]*gl.Pipeline, 0, len(tt.polls))
				for _, s := range tt.polls {
					polls = append(polls, &gl.Pipeline{Status: s})
				}
				expectPipeline(tc, polls...)

				// Act
				err := api.WorkflowStatusShouldBe(ctx, tt.status)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantMessage != "" {
					assert.ErrorContains(t, err, tt.wantMessage)
				}
			})
		})
	}
}

func TestGitlabAPIWorkflowStatusShouldBeRejectsInput(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		pipeline int64
		wantErr  error
	}{
		{"an unknown status", "DONE", testPipeline, workflow.ErrUnknownStatus},
		{"no workflow yet", "SUCCEEDED", 0, ErrNoWorkflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectations are set: the sentence must fail before calling GitLab.
			api, _ := newWorkflowAPI(t)
			api.state.pipeline = tt.pipeline

			// Act
			err := api.WorkflowStatusShouldBe(t.Context(), tt.status)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestGitlabAPIWorkflowShouldTake(t *testing.T) {
	tests := []struct {
		name     string
		atLeast  bool
		duration string
		polls    []*gl.Pipeline
		wantErr  error
	}{
		{name: "at most, within the limit", duration: "10m", polls: []*gl.Pipeline{{Status: "running"}, {Status: "success", Duration: 300}}},
		{name: "at most, over the limit", duration: "10m", polls: []*gl.Pipeline{{Status: "failed", Duration: 900}}, wantErr: ErrNotMet},
		{name: "at least, over the limit", atLeast: true, duration: "1m", polls: []*gl.Pipeline{{Status: "success", Duration: 300}}},
		{name: "at least, under the limit", atLeast: true, duration: "10m", polls: []*gl.Pipeline{{Status: "success", Duration: 300}}, wantErr: ErrNotMet},
		{name: "a workflow waiting for a user", duration: "10m", polls: []*gl.Pipeline{{Status: "manual"}}, wantErr: workflow.ErrUnexpectedStatus},
		{name: "a workflow that never finishes", duration: "10m", polls: []*gl.Pipeline{{Status: "running"}}, wantErr: watch.ErrExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowAPI(t)
				expectPipeline(tc, tt.polls...)
				sentence := api.WorkflowShouldTakeAtMost
				if tt.atLeast {
					sentence = api.WorkflowShouldTakeAtLeast
				}

				// Act
				err := sentence(ctx, tt.duration)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}

func TestGitlabAPIWorkflowShouldTakeRejectsADuration(t *testing.T) {
	// Arrange
	api, _ := newWorkflowAPI(t)

	// Act
	err := api.WorkflowShouldTakeAtMost(t.Context(), "ten minutes")

	// Assert
	require.ErrorContains(t, err, `duration "ten minutes"`)
}

func TestGitlabAPIWorkflowArtifactsAreUnsupported(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(*GitlabAPI) error
	}{
		{"an artifact", func(a *GitlabAPI) error { return a.WorkflowShouldHaveAnArtifact(t.Context(), "report.xml") }},
		{"the artifacts", func(a *GitlabAPI) error { return a.WorkflowShouldHaveTheArtifacts(t.Context(), nil) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, _ := newWorkflowAPI(t)

			// Act
			err := tt.sentence(api)

			// Assert
			require.ErrorIs(t, err, ErrUnsupported)
			assert.ErrorContains(t, err, "artifacts belong to jobs")
		})
	}
}

func TestBoundCheck(t *testing.T) {
	tests := []struct {
		name    string
		bound   bound
		took    time.Duration
		wantErr error
	}{
		{"at most, under", atMost, 4 * time.Minute, nil},
		{"at most, equal", atMost, 5 * time.Minute, nil},
		{"at most, over", atMost, 6 * time.Minute, ErrNotMet},
		{"at least, over", atLeast, 6 * time.Minute, nil},
		{"at least, equal", atLeast, 5 * time.Minute, nil},
		{"at least, under", atLeast, 4 * time.Minute, ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			b := tt.bound

			// Act
			err := b.check("job build", tt.took, 5*time.Minute)

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}
