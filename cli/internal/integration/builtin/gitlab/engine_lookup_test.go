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

	"github.com/delfimarime/hecate/cli/internal/kit/runs"
	"github.com/delfimarime/hecate/plugin-sdk/scenario"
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
	s := openState(t)
	api, tc := newEngineOn(t, s)
	require.NoError(t, s.WithGitRef(scenario.GitRef{Branch: "develop", SHA: testSHA, Event: scenario.EventPush}))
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
		ref  scenario.GitRef
		want trigger
	}{
		{name: "a push, by its commit", ref: scenario.GitRef{Branch: "develop", SHA: testSHA, Event: scenario.EventPush, At: opened}, want: trigger{sha: testSHA}},
		{
			name: "a merge request event, by its merge request and time",
			ref:  scenario.GitRef{Branch: "feature", SHA: testSHA, MergeRequest: scenario.MergeRequest{ID: 12}, Event: scenario.EventMergeRequest, At: opened},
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

func TestFinderRecordUndoesTheRunningPipeline(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(tc *gltest.TestClient)
		wantErr string
	}{
		{
			name: "a running pipeline is canceled",
			setup: func(tc *gltest.TestClient) {
				tc.MockPipelines.EXPECT().GetPipeline(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline, Status: "running"}, &gl.Response{}, nil)
				tc.MockPipelines.EXPECT().CancelPipelineBuild(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{}, &gl.Response{}, nil)
			},
		},
		{
			name: "a pipeline with a status Hecate does not know is canceled",
			setup: func(tc *gltest.TestClient) {
				tc.MockPipelines.EXPECT().GetPipeline(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline, Status: "waiting_for_callback"}, &gl.Response{}, nil)
				tc.MockPipelines.EXPECT().CancelPipelineBuild(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{}, &gl.Response{}, nil)
			},
		},
		{
			name: "a finished pipeline is left alone",
			setup: func(tc *gltest.TestClient) {
				tc.MockPipelines.EXPECT().GetPipeline(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline, Status: "success"}, &gl.Response{}, nil)
			},
		},
		{
			name: "the pipeline cannot be read",
			setup: func(tc *gltest.TestClient) {
				tc.MockPipelines.EXPECT().GetPipeline(testProject.ID, testPipeline, gomock.Any()).Return(nil, &gl.Response{}, errGitLab)
			},
			wantErr: "gitlab: cancel pipeline 901",
		},
		{
			name: "the pipeline cannot be canceled",
			setup: func(tc *gltest.TestClient) {
				tc.MockPipelines.EXPECT().GetPipeline(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline, Status: "pending"}, &gl.Response{}, nil)
				tc.MockPipelines.EXPECT().CancelPipelineBuild(testProject.ID, testPipeline, gomock.Any()).Return(nil, &gl.Response{}, errGitLab)
			},
			wantErr: "gitlab: cancel pipeline 901",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newEngine(t)
			finder{api}.Record(testPipeline)
			tt.setup(tc)

			// Act
			err := api.Cleanup(t.Context())

			// Assert
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, errGitLab)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestEngineWorkflowShouldBeTriggered(t *testing.T) {
	tests := []struct {
		name         string
		sentence     func(*CI, context.Context) error
		polls        [][]*gl.PipelineInfo
		wantRecorded bool
		wantErr      error
	}{
		{name: "a workflow appears", sentence: (*CI).WorkflowShouldBeTriggered, polls: [][]*gl.PipelineInfo{nil, {{ID: testPipeline}}}, wantRecorded: true},
		{name: "none, but a workflow appears", sentence: (*CI).NoWorkflowShouldBeTriggered, polls: [][]*gl.PipelineInfo{nil, {{ID: testPipeline}}}, wantRecorded: true, wantErr: ErrNotMet},
		{name: "none, and none appears", sentence: (*CI).NoWorkflowShouldBeTriggered, polls: [][]*gl.PipelineInfo{nil}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newTriggeredAPI(t)
				expectPushPipelines(tc, tt.polls...)

				// Act
				err := tt.sentence(api, ctx)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantRecorded {
					tc.MockPipelines.EXPECT().GetPipeline(testProject.ID, testPipeline, gomock.Any()).Return(&gl.Pipeline{Status: "success"}, &gl.Response{}, nil)
				}
				require.NoError(t, api.Cleanup(ctx), "only a found pipeline is undone")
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
