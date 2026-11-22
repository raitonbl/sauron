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

	"github.com/delfimarime/hecate/cli/pkg/kit/runs"
	"github.com/delfimarime/hecate/cli/pkg/kit/watch"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/delfimarime/hecate/cli/pkg/workflow"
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
func newTriggeredAPI(t *testing.T) (*CI, *gltest.TestClient) {
	api, tc := newEngine(t)
	recordRef(t, api, plugin.GitRef{Branch: "develop", SHA: testSHA, Event: plugin.EventPush})
	return api, tc
}

func TestFinderRequire(t *testing.T) {
	tests := []struct {
		name    string
		project *gl.Project
		wantErr error
	}{
		{name: "the project is named", project: testProject},
		{name: "no project yet", wantErr: ErrNoProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, _ := newEngine(t)
			api.state.project = tt.project

			// Act
			err := finder{api}.Require()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestFinderTrigger(t *testing.T) {
	opened := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		ref  plugin.GitRef
		want trigger
	}{
		{name: "a push, by its commit", ref: plugin.GitRef{Branch: "develop", SHA: testSHA, Event: plugin.EventPush, At: opened}, want: trigger{sha: testSHA}},
		{
			name: "a merge request event, by its merge request and time",
			ref:  plugin.GitRef{Branch: "feature", SHA: testSHA, MergeRequest: plugin.MergeRequest{ID: 12}, Event: plugin.EventMergeRequest, At: opened},
			want: trigger{mergeRequest: 12, after: opened},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ref := tt.ref

			// Act
			got := finder{}.Trigger(ref)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFinderFindsThePushPipelines(t *testing.T) {
	// Arrange
	api, tc := newEngine(t)
	expectPushPipelines(tc, []*gl.PipelineInfo{{ID: 1, Name: "build"}, {ID: testPipeline, Name: "release main"}})

	// Act
	got, err := finder{api}.Find(t.Context(), trigger{sha: testSHA})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []runs.Run[int64]{{ID: 1, Name: "build"}, {ID: testPipeline, Name: "release main"}}, got)
}

func TestFinderFindsTheMergeRequestPipelines(t *testing.T) {
	// Arrange
	opened := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	before, after := opened.Add(-time.Minute), opened.Add(time.Minute)
	api, tc := newEngine(t)
	tc.MockMergeRequests.EXPECT().ListMergeRequestPipelines(testProject.ID, int64(12), gomock.Any()).Return([]*gl.PipelineInfo{
		{ID: 1, Source: sourceMergeRequest, CreatedAt: &before},
		{ID: 2, Source: sourcePush, CreatedAt: &after},
		{ID: 3, Name: "verify", Source: sourceMergeRequest, CreatedAt: &after},
		{ID: 4, Source: sourceMergeRequest, CreatedAt: &opened},
		{ID: 5, Source: sourceMergeRequest},
	}, &gl.Response{}, nil)

	// Act
	got, err := finder{api}.Find(t.Context(), trigger{mergeRequest: 12, after: opened})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []runs.Run[int64]{{ID: 3, Name: "verify"}, {ID: 4}}, got, "merge request pipelines created since the event")
}

func TestFinderFindFails(t *testing.T) {
	errGitLabDown := errors.New("500 Internal Server Error")
	tests := []struct {
		name    string
		t       trigger
		setup   func(*gltest.TestClient)
		wantErr string
	}{
		{
			name: "the push pipelines",
			t:    trigger{sha: testSHA},
			setup: func(tc *gltest.TestClient) {
				tc.MockPipelines.EXPECT().ListProjectPipelines(testProject.ID, gomock.Any(), gomock.Any()).Return(nil, &gl.Response{}, errGitLabDown)
			},
			wantErr: "gitlab: pipelines of commit " + testSHA,
		},
		{
			name: "the merge request pipelines",
			t:    trigger{mergeRequest: 12},
			setup: func(tc *gltest.TestClient) {
				tc.MockMergeRequests.EXPECT().ListMergeRequestPipelines(testProject.ID, int64(12), gomock.Any()).Return(nil, &gl.Response{}, errGitLabDown)
			},
			wantErr: "gitlab: pipelines of merge request !12",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newEngine(t)
			tt.setup(tc)

			// Act
			_, err := finder{api}.Find(t.Context(), tt.t)

			// Assert
			require.ErrorIs(t, err, errGitLabDown)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestFinderRecord(t *testing.T) {
	// Arrange
	api, _ := newEngine(t)

	// Act
	finder{api}.Record(testPipeline)

	// Assert
	assert.Equal(t, []Resource{{Kind: KindPipeline, Project: testProject.ID, ID: testPipeline}}, api.state.Resources())
}

func TestEngineWorkflowShouldBeTriggered(t *testing.T) {
	tests := []struct {
		name    string
		negated bool
		polls   [][]*gl.PipelineInfo
		wantErr error
	}{
		{name: "a workflow appears", polls: [][]*gl.PipelineInfo{nil, {{ID: testPipeline}}}},
		{name: "negated, a workflow appears", negated: true, polls: [][]*gl.PipelineInfo{nil, {{ID: testPipeline}}}, wantErr: ErrNotMet},
		{name: "negated, none appears", negated: true, polls: [][]*gl.PipelineInfo{nil}},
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
				if !errors.Is(err, watch.ErrExpired) && tt.wantErr == nil && !tt.negated {
					assert.Equal(t, []Resource{{Kind: KindPipeline, Project: testProject.ID, ID: testPipeline}}, api.state.Resources())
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
		assert.Equal(t, testPipeline, pipelineOf(t, api))
	})
}
