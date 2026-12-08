package gitlab

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

// Each lookup of testSHA's push pipelines returns the next poll, then the last one again.
func expectPushPipelines(tc *mockedGitLab, polls ...[]*gl.PipelineInfo) {
	want := &gl.ListProjectPipelinesOptions{SHA: new(testSHA), Source: new(sourcePush)}
	for i, p := range polls {
		call := tc.pipelines.On("ListProjectPipelines", testProject.ID, want, mock.Anything).
			Return(p, &gl.Response{}, nil)
		if i < len(polls)-1 {
			call.Once()
		}
		call.Maybe()
	}
}

// The options of a lookup of merge request 12's pipelines on ref (head or merge) since after.
func mergeRequestPipelinesOptions(ref string, after time.Time) *gl.ListProjectPipelinesOptions {
	return &gl.ListProjectPipelinesOptions{
		Ref:          new("refs/merge-requests/12/" + ref),
		Source:       new(sourceMergeRequest),
		CreatedAfter: new(after),
	}
}

func newTriggeredAPI(t *testing.T) (*CI, *mockedGitLab) {
	s := openState(t)
	api, tc := newEngineOn(t, s)
	require.NoError(t, s.SetGitRef(step.GitRef{Branch: "develop", SHA: testSHA, Event: step.EventPush}))
	return api, tc
}

func TestRunFinderQueryFor(t *testing.T) {
	opened := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		ref  step.GitRef
		want runQuery
	}{
		{name: "a push, by its commit", ref: step.GitRef{Branch: "develop", SHA: testSHA, Event: step.EventPush, At: opened}, want: runQuery{sha: testSHA}},
		{
			name: "a merge request event, by its merge request and time",
			ref:  step.GitRef{Branch: "feature", SHA: testSHA, MergeRequest: step.MergeRequest{ID: 12}, Event: step.EventMergeRequest, At: opened},
			want: runQuery{mergeRequest: 12, after: opened},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			ref := tt.ref

			// Act
			got := runFinder{}.QueryFor(ref)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunFinderFindsThePushPipelines(t *testing.T) {
	// Arrange
	api, tc := newEngine(t)
	expectPushPipelines(tc, []*gl.PipelineInfo{{ID: 1, Name: "build"}, {ID: testPipeline, IID: 12, Name: "release main"}})

	// Act
	got, err := runFinder{api}.Find(t.Context(), runQuery{sha: testSHA})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []lifecycle.RunCandidate[int64]{{ID: 1, Name: "build"}, {ID: testPipeline, Name: "release main", IID: 12}}, got)
}

func TestRunFinderFindsTheMergeRequestPipelines(t *testing.T) {
	// Arrange
	opened := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	before, after := opened.Add(-time.Minute), opened.Add(time.Minute)
	api, tc := newEngine(t)
	tc.pipelines.On("ListProjectPipelines", testProject.ID, mergeRequestPipelinesOptions("head", opened), mock.Anything).Return([]*gl.PipelineInfo{
		{ID: 1, Source: sourceMergeRequest, CreatedAt: &before},
		{ID: 2, Source: sourcePush, CreatedAt: &after},
		{ID: 3, Name: "verify", Source: sourceMergeRequest, CreatedAt: &after},
		{ID: 4, Source: sourceMergeRequest, CreatedAt: &opened},
		{ID: 5, Source: sourceMergeRequest},
	}, &gl.Response{}, nil).Once()
	tc.pipelines.On("ListProjectPipelines", testProject.ID, mergeRequestPipelinesOptions("merge", opened), mock.Anything).Return([]*gl.PipelineInfo{
		{ID: 3, Name: "verify", Source: sourceMergeRequest, CreatedAt: &after},
		{ID: 6, Name: "merged results", Source: sourceMergeRequest, CreatedAt: &after},
	}, &gl.Response{}, nil).Once()

	// Act
	got, err := runFinder{api}.Find(t.Context(), runQuery{mergeRequest: 12, after: opened})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []lifecycle.RunCandidate[int64]{{ID: 3, Name: "verify"}, {ID: 4}, {ID: 6, Name: "merged results"}}, got, "merge request pipelines of both refs created since the event, each once")
}

func TestRunFinderFindReadsEveryPage(t *testing.T) {
	opened := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name  string
		t     runQuery
		setup func(tc *mockedGitLab)
		want  []lifecycle.RunCandidate[int64]
	}{
		{
			name: "the push pipelines",
			t:    runQuery{sha: testSHA},
			setup: func(tc *mockedGitLab) {
				want := &gl.ListProjectPipelinesOptions{SHA: new(testSHA), Source: new(sourcePush)}
				mock.InOrder(
					tc.pipelines.On("ListProjectPipelines", testProject.ID, want, mock.Anything).
						Return([]*gl.PipelineInfo{{ID: 1, Name: "build"}}, &gl.Response{NextPage: 2}, nil).Once(),
					tc.pipelines.On("ListProjectPipelines", testProject.ID, want, mock.Anything).
						Return([]*gl.PipelineInfo{{ID: 2, Name: "release"}}, &gl.Response{}, nil).Once(),
				)
			},
			want: []lifecycle.RunCandidate[int64]{{ID: 1, Name: "build"}, {ID: 2, Name: "release"}},
		},
		{
			name: "the merge request pipelines",
			t:    runQuery{mergeRequest: 12, after: opened},
			setup: func(tc *mockedGitLab) {
				head, merge := mergeRequestPipelinesOptions("head", opened), mergeRequestPipelinesOptions("merge", opened)
				mock.InOrder(
					tc.pipelines.On("ListProjectPipelines", testProject.ID, head, mock.Anything).
						Return([]*gl.PipelineInfo{{ID: 1, Source: sourceMergeRequest, CreatedAt: &opened}}, &gl.Response{NextPage: 2}, nil).Once(),
					tc.pipelines.On("ListProjectPipelines", testProject.ID, head, mock.Anything).
						Return([]*gl.PipelineInfo{{ID: 2, Source: sourceMergeRequest, CreatedAt: &opened}}, &gl.Response{}, nil).Once(),
					tc.pipelines.On("ListProjectPipelines", testProject.ID, merge, mock.Anything).
						Return([]*gl.PipelineInfo{{ID: 3, Source: sourceMergeRequest, CreatedAt: &opened}}, &gl.Response{NextPage: 2}, nil).Once(),
					tc.pipelines.On("ListProjectPipelines", testProject.ID, merge, mock.Anything).
						Return([]*gl.PipelineInfo{{ID: 4, Source: sourceMergeRequest, CreatedAt: &opened}}, &gl.Response{}, nil).Once(),
				)
			},
			want: []lifecycle.RunCandidate[int64]{{ID: 1}, {ID: 2}, {ID: 3}, {ID: 4}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newEngine(t)
			tt.setup(tc)

			// Act
			got, err := runFinder{api}.Find(t.Context(), tt.t)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunFinderFindFails(t *testing.T) {
	tests := []struct {
		name    string
		t       runQuery
		setup   func(*mockedGitLab)
		wantMsg string
	}{
		{
			name: "the push pipelines",
			t:    runQuery{sha: testSHA},
			setup: func(tc *mockedGitLab) {
				tc.pipelines.On("ListProjectPipelines", testProject.ID, mock.Anything, mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()
			},
			wantMsg: "gitlab: pipelines of commit " + testSHA,
		},
		{
			name: "the merge request pipelines on its head ref",
			t:    runQuery{mergeRequest: 12},
			setup: func(tc *mockedGitLab) {
				tc.pipelines.On("ListProjectPipelines", testProject.ID, mergeRequestPipelinesOptions("head", time.Time{}), mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()
			},
			wantMsg: "gitlab: pipelines of merge request !12",
		},
		{
			name: "the merge request pipelines on its merge ref",
			t:    runQuery{mergeRequest: 12},
			setup: func(tc *mockedGitLab) {
				tc.pipelines.On("ListProjectPipelines", testProject.ID, mergeRequestPipelinesOptions("head", time.Time{}), mock.Anything).Return(nil, &gl.Response{}, nil).Once()
				tc.pipelines.On("ListProjectPipelines", testProject.ID, mergeRequestPipelinesOptions("merge", time.Time{}), mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()
			},
			wantMsg: "gitlab: pipelines of merge request !12",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newEngine(t)
			tt.setup(tc)

			// Act
			_, err := runFinder{api}.Find(t.Context(), tt.t)

			// Assert
			require.ErrorIs(t, err, errBoom)
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestRunFinderRecordUndoesTheRunningPipeline(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(tc *mockedGitLab)
		wantMsg string
	}{
		{
			name: "a running pipeline is canceled",
			setup: func(tc *mockedGitLab) {
				tc.pipelines.On("GetPipeline", testProject.ID, testPipeline, mock.Anything).Return(&gl.Pipeline{ID: testPipeline, Status: "running"}, &gl.Response{}, nil).Once()
				tc.pipelines.On("CancelPipelineBuild", testProject.ID, testPipeline, mock.Anything).Return(&gl.Pipeline{}, &gl.Response{}, nil).Once()
			},
		},
		{
			name: "a pipeline with a status Sauron does not know is canceled",
			setup: func(tc *mockedGitLab) {
				tc.pipelines.On("GetPipeline", testProject.ID, testPipeline, mock.Anything).Return(&gl.Pipeline{ID: testPipeline, Status: "waiting_for_callback"}, &gl.Response{}, nil).Once()
				tc.pipelines.On("CancelPipelineBuild", testProject.ID, testPipeline, mock.Anything).Return(&gl.Pipeline{}, &gl.Response{}, nil).Once()
			},
		},
		{
			name: "a finished pipeline is left alone",
			setup: func(tc *mockedGitLab) {
				tc.pipelines.On("GetPipeline", testProject.ID, testPipeline, mock.Anything).Return(&gl.Pipeline{ID: testPipeline, Status: "success"}, &gl.Response{}, nil).Once()
			},
		},
		{
			name: "the pipeline cannot be read",
			setup: func(tc *mockedGitLab) {
				tc.pipelines.On("GetPipeline", testProject.ID, testPipeline, mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()
			},
			wantMsg: "gitlab: cancel pipeline 901",
		},
		{
			name: "the pipeline cannot be canceled",
			setup: func(tc *mockedGitLab) {
				tc.pipelines.On("GetPipeline", testProject.ID, testPipeline, mock.Anything).Return(&gl.Pipeline{ID: testPipeline, Status: "pending"}, &gl.Response{}, nil).Once()
				tc.pipelines.On("CancelPipelineBuild", testProject.ID, testPipeline, mock.Anything).Return(nil, &gl.Response{}, errBoom).Once()
			},
			wantMsg: "gitlab: cancel pipeline 901",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newEngine(t)
			runFinder{api}.Record(testPipeline)
			tt.setup(tc)

			// Act
			err := api.Cleanup(t.Context(), lifecycle.UndoOptions{})

			// Assert
			if tt.wantMsg == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, errBoom)
			assert.ErrorContains(t, err, tt.wantMsg)
		})
	}
}

func TestEngineExpectationsWaitForTheWorkflow(t *testing.T) {
	inBubble(t, func(t *testing.T, ctx context.Context) {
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
