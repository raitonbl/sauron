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

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/pattern"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

const testSHA = "4f2a9c1"

// expectPushPipelines makes each lookup of testSHA's push pipelines return the next
// poll, then the last one again.
func expectPushPipelines(tc *gltest.TestClient, polls ...[]*gl.PipelineInfo) {
	n := 0
	want := &gl.ListProjectPipelinesOptions{SHA: new(testSHA), Source: new(sourcePush)}
	tc.MockPipelines.EXPECT().
		ListProjectPipelines(testProject.ID, want, gomock.Any()).
		DoAndReturn(func(any, *gl.ListProjectPipelinesOptions, ...gl.RequestOptionFunc) ([]*gl.PipelineInfo, *gl.Response, error) {
			p := polls[min(n, len(polls)-1)]
			n++
			return p, &gl.Response{}, nil
		}).
		AnyTimes()
}

// newTriggeredAPI returns an Engine whose repository last pushed testSHA, with its
// workflow not found yet.
func newTriggeredAPI(t *testing.T) (*Engine, *gltest.TestClient) {
	api, tc := newWorkflowEngine(t)
	recordRef(t, api, workflow.GitRef{Branch: "develop", SHA: testSHA, Event: workflow.EventPush})
	return api, tc
}

func TestEngineRequireWorkflow(t *testing.T) {
	tests := []struct {
		name     string
		project  *gl.Project
		pipeline int64
		ref      *workflow.GitRef
		wantErr  error
	}{
		{name: "no project yet", pipeline: testPipeline, wantErr: ErrNoProject},
		{name: "no action yet", project: testProject, wantErr: ErrNoWorkflow},
		{name: "a ref with no Git event", project: testProject, ref: &workflow.GitRef{Branch: "develop"}, wantErr: ErrNoWorkflow},
		{name: "a workflow the action returned", project: testProject, pipeline: testPipeline},
		{name: "a workflow a push caused", project: testProject, ref: &workflow.GitRef{Branch: "develop", SHA: testSHA, Event: workflow.EventPush}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api := NewRepository(gltest.NewTestClient(t).Client, workflow.NewState()).Engine()
			api.state.project, api.state.pipeline = tt.project, tt.pipeline
			if tt.ref != nil {
				recordRef(t, api, *tt.ref)
			}

			// Act
			err := api.requireWorkflow()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestEngineWorkflowFindsThePushPipeline(t *testing.T) {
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

func TestEngineWorkflowFindsTheMergeRequestPipeline(t *testing.T) {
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
			api, tc := newWorkflowEngine(t)
			api.state.workflowName = tt.using
			recordRef(t, api, workflow.GitRef{Branch: "feature", MergeRequest: 12, Event: workflow.EventMergeRequest, At: opened})
			tc.MockMergeRequests.EXPECT().ListMergeRequestPipelines(testProject.ID, int64(12), gomock.Any()).Return(tt.pipelines, &gl.Response{}, nil)

			// Act
			_, pipeline, err := api.workflow(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantPipeline, pipeline)
		})
	}
}

func TestEngineWorkflowDoesNotLookForAKnownWorkflow(t *testing.T) {
	// Arrange
	// No expectations are set: a known workflow is not looked for.
	api, _ := newWorkflowEngine(t)

	// Act
	project, pipeline, err := api.workflow(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Same(t, testProject, project)
	assert.Equal(t, testPipeline, pipeline)
}

func TestEngineWorkflowShouldBeTriggered(t *testing.T) {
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
				var form workflow.NegatedGitEngine = api
				if tt.negated {
					form = api.NotGit()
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

func TestEngineExpectationsWaitForTheWorkflow(t *testing.T) {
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

func TestEngineUsingWorkflow(t *testing.T) {
	tests := []struct {
		name    string
		wantErr error
	}{
		{name: "release *"},
		{name: "build"},
		{name: "release [0-9]", wantErr: pattern.ErrUnsupportedPattern},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectations are set: naming the workflow does not call GitLab.
			api, _ := newEngine(t)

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

func TestEngineStartWorkflow(t *testing.T) {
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
			api, _ := newEngine(t)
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

func TestEngineFollowsAGitEventOnce(t *testing.T) {
	// Arrange
	api, tc := newTriggeredAPI(t)
	expectPushPipelines(tc, []*gl.PipelineInfo{{ID: testPipeline}})
	_, _, err := api.workflow(t.Context())
	require.NoError(t, err)

	// Act
	err = api.requireWorkflow()

	// Assert
	require.NoError(t, err)
	assert.Equal(t, testPipeline, api.state.pipeline, "the event already followed does not reset the workflow")
	assert.Nil(t, api.state.trigger)
}
