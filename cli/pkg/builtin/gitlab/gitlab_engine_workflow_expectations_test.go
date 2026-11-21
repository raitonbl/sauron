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

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/runs"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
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

func TestEngineWorkflowStatusShouldBe(t *testing.T) {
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
				api, tc := newWorkflowEngine(t)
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

func TestEngineWorkflowStatusShouldBeRejectsInput(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		started bool
		wantErr error
	}{
		{"an unknown status", "DONE", true, workflow.ErrUnknownStatus},
		{"no workflow yet", "SUCCEEDED", false, runs.ErrNoWorkflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectations are set: the sentence must fail before calling GitLab.
			api, _ := newEngine(t)
			if tt.started {
				api, _ = newWorkflowEngine(t)
			}

			// Act
			err := api.WorkflowStatusShouldBe(t.Context(), tt.status)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestEngineWorkflowShouldTake(t *testing.T) {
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
				api, tc := newWorkflowEngine(t)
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

func TestEngineWorkflowShouldTakeRejectsADuration(t *testing.T) {
	// Arrange
	api, _ := newWorkflowEngine(t)

	// Act
	err := api.WorkflowShouldTakeAtMost(t.Context(), "ten minutes")

	// Assert
	require.ErrorContains(t, err, `duration "ten minutes"`)
}

func TestEngineWorkflowArtifactsAreUnsupported(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(*Engine) error
	}{
		{"an artifact", func(a *Engine) error { return a.WorkflowShouldHaveAnArtifact(t.Context(), "report.xml") }},
		{"the artifacts", func(a *Engine) error { return a.WorkflowShouldHaveTheArtifacts(t.Context(), nil) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, _ := newWorkflowEngine(t)

			// Act
			err := tt.sentence(api)

			// Assert
			require.ErrorIs(t, err, ErrUnsupported)
			assert.ErrorContains(t, err, "artifacts belong to jobs")
		})
	}
}
