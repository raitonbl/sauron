package gitlab

import (
	"context"
	"errors"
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

const testSHA = "4f2a9c1"

// expectPushPipelines makes each lookup of testSHA's push pipelines return the next
// poll, then the last one again.
func expectPushPipelines(tc *gltest.TestClient, polls ...[]*gl.PipelineInfo) {
	n := 0
	want := &gl.ListProjectPipelinesOptions{SHA: gl.Ptr(testSHA), Source: gl.Ptr(sourcePush)}
	tc.MockPipelines.EXPECT().
		ListProjectPipelines(testProject.ID, want, gomock.Any()).
		DoAndReturn(func(any, *gl.ListProjectPipelinesOptions, ...gl.RequestOptionFunc) ([]*gl.PipelineInfo, *gl.Response, error) {
			p := polls[min(n, len(polls)-1)]
			n++
			return p, &gl.Response{}, nil
		}).
		AnyTimes()
}

// newTriggeredAPI returns a GitlabAPI whose last action pushed testSHA, with its
// workflow not found yet.
func newTriggeredAPI(t *testing.T) (*GitlabAPI, *gltest.TestClient) {
	api, tc := newWorkflowAPI(t)
	api.expectWorkflow(trigger{sha: testSHA})
	return api, tc
}

func TestGitlabAPIRequireWorkflow(t *testing.T) {
	tests := []struct {
		name     string
		project  *gl.Project
		pipeline int64
		trigger  *trigger
		wantErr  error
	}{
		{name: "no project yet", pipeline: testPipeline, wantErr: ErrNoProject},
		{name: "no action yet", project: testProject, wantErr: ErrNoWorkflow},
		{name: "a workflow the action returned", project: testProject, pipeline: testPipeline},
		{name: "a workflow to find", project: testProject, trigger: &trigger{sha: testSHA}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api := New(gltest.NewTestClient(t).Client)
			api.state.project, api.state.pipeline, api.state.trigger = tt.project, tt.pipeline, tt.trigger

			// Act
			err := api.requireWorkflow()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestGitlabAPIWorkflowFindsThePushPipeline(t *testing.T) {
	tests := []struct {
		name         string
		using        string
		found        []*gl.PipelineInfo
		wantErr      error
		wantPipeline int64
	}{
		{name: "one pipeline", found: []*gl.PipelineInfo{{ID: testPipeline}}, wantPipeline: testPipeline},
		{name: "none yet", found: nil, wantErr: errWorkflowNotYet},
		{name: "more than one", found: []*gl.PipelineInfo{{ID: 1}, {ID: 2}}, wantErr: ErrAmbiguousWorkflow},
		{
			name:         "more than one, one of them the workflow used",
			using:        "release *",
			found:        []*gl.PipelineInfo{{ID: 1, Name: "build"}, {ID: testPipeline, Name: "release main"}},
			wantPipeline: testPipeline,
		},
		{name: "none of them the workflow used", using: "release", found: []*gl.PipelineInfo{{ID: 1, Name: "build"}}, wantErr: errWorkflowNotYet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newTriggeredAPI(t)
			api.state.workflowName = tt.using
			expectPushPipelines(tc, tt.found)

			// Act
			_, pipeline, err := api.workflow(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantPipeline, pipeline)
			if tt.wantErr == nil {
				assert.Nil(t, api.state.trigger, "the trigger is spent once the workflow is found")
				assert.Equal(t, []Resource{{Kind: KindPipeline, Project: testProject.ID, ID: testPipeline}}, api.state.Resources())
			}
		})
	}
}

func TestGitlabAPIWorkflowFindsTheMergeRequestPipeline(t *testing.T) {
	opened := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	before, after := opened.Add(-time.Minute), opened.Add(time.Minute)
	tests := []struct {
		name         string
		using        string
		pipelines    []*gl.PipelineInfo
		wantErr      error
		wantPipeline int64
	}{
		{
			name: "the merge request pipeline created after the action",
			pipelines: []*gl.PipelineInfo{
				{ID: 1, Source: sourceMergeRequest, CreatedAt: &before},
				{ID: 2, Source: sourcePush, CreatedAt: &after},
				{ID: 3, Source: sourceMergeRequest, CreatedAt: &after},
			},
			wantPipeline: 3,
		},
		{name: "only older pipelines", pipelines: []*gl.PipelineInfo{{ID: 1, Source: sourceMergeRequest, CreatedAt: &before}}, wantErr: errWorkflowNotYet},
		{
			name: "two after the action",
			pipelines: []*gl.PipelineInfo{
				{ID: 3, Source: sourceMergeRequest, CreatedAt: &after},
				{ID: 4, Source: sourceMergeRequest, CreatedAt: &opened},
			},
			wantErr: ErrAmbiguousWorkflow,
		},
		{
			name:  "two after the action, one of them the workflow used",
			using: "verify",
			pipelines: []*gl.PipelineInfo{
				{ID: 3, Name: "verify", Source: sourceMergeRequest, CreatedAt: &after},
				{ID: 4, Name: "deploy", Source: sourceMergeRequest, CreatedAt: &opened},
			},
			wantPipeline: 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newWorkflowAPI(t)
			api.state.workflowName = tt.using
			api.expectWorkflow(trigger{mergeRequest: 12, after: opened})
			tc.MockMergeRequests.EXPECT().ListMergeRequestPipelines(testProject.ID, int64(12), gomock.Any()).Return(tt.pipelines, &gl.Response{}, nil)

			// Act
			_, pipeline, err := api.workflow(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantPipeline, pipeline)
		})
	}
}

func TestGitlabAPIWorkflowDoesNotLookForAKnownWorkflow(t *testing.T) {
	// Arrange
	// No expectations are set: a known workflow is not looked for.
	api, _ := newWorkflowAPI(t)

	// Act
	project, pipeline, err := api.workflow(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Same(t, testProject, project)
	assert.Equal(t, testPipeline, pipeline)
}

func TestGitlabAPIWorkflowShouldBeTriggered(t *testing.T) {
	tests := []struct {
		name    string
		negated bool
		polls   [][]*gl.PipelineInfo
		wantErr error
	}{
		{name: "a workflow appears", polls: [][]*gl.PipelineInfo{nil, {{ID: testPipeline}}}},
		{name: "no workflow appears", polls: [][]*gl.PipelineInfo{nil}, wantErr: watch.ErrExpired},
		{name: "negated, no workflow appears", negated: true, polls: [][]*gl.PipelineInfo{nil}},
		{name: "negated, a workflow appears", negated: true, polls: [][]*gl.PipelineInfo{nil, {{ID: testPipeline}}}, wantErr: ErrNotMet},
		{name: "more than one workflow", polls: [][]*gl.PipelineInfo{{{ID: 1}, {ID: 2}}}, wantErr: ErrAmbiguousWorkflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newTriggeredAPI(t)
				expectPushPipelines(tc, tt.polls...)
				var form workflow.NegatedWorkflowAPI = api
				if tt.negated {
					form = api.Not()
				}

				// Act
				err := form.WorkflowShouldBeTriggered(ctx)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if errors.Is(tt.wantErr, watch.ErrExpired) {
					assert.ErrorContains(t, err, "no workflow found yet")
				}
			})
		})
	}
}

func TestGitlabAPIExpectationsWaitForTheWorkflow(t *testing.T) {
	inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
		// Arrange
		api, tc := newTriggeredAPI(t)
		expectPushPipelines(tc, nil, nil, []*gl.PipelineInfo{{ID: testPipeline}})
		expectPipeline(tc, &gl.Pipeline{Status: "success"})

		// Act
		err := api.WorkflowStatusShouldBe(ctx, "SUCCEEDED")

		// Assert
		require.NoError(t, err)
		assert.Equal(t, testPipeline, api.state.pipeline)
	})
}

func TestGitlabAPIUsingWorkflow(t *testing.T) {
	tests := []struct {
		name    string
		wantErr error
	}{
		{name: "release *"},
		{name: "build"},
		{name: "release [0-9]", wantErr: workflow.ErrUnsupportedPattern},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectations are set: naming the workflow does not call GitLab.
			api, _ := newProjectAPI(t)

			// Act
			_, err := api.UsingWorkflow(t.Context(), tt.name)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Equal(t, tt.name, api.state.workflowName)
			}
		})
	}
}

func TestGitlabAPIStartWorkflow(t *testing.T) {
	tests := []struct {
		name    string
		using   string
		started string
		wantErr error
	}{
		{name: "no workflow named", started: "anything"},
		{name: "the workflow named", using: "release *", started: "release main"},
		{name: "another workflow", using: "release *", started: "build", wantErr: ErrOtherWorkflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, _ := newProjectAPI(t)
			api.state.workflowName = tt.using

			// Act
			err := api.startWorkflow(testPipeline, tt.started)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, testPipeline, api.state.pipeline)
			assert.Equal(t, []Resource{{Kind: KindPipeline, Project: testProject.ID, ID: testPipeline}}, api.state.Resources(), "a started pipeline is cleaned up either way")
		})
	}
}
