package gitlab

import (
	"context"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/worktree"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

func TestEngineWorkflowIsStartedOnBranch(t *testing.T) {
	tests := []struct {
		name   string
		ref    *workflow.GitRef
		params *godog.Table
		want   *gl.CreatePipelineOptions
	}{
		{name: "on the default branch", want: &gl.CreatePipelineOptions{Ref: new("main")}},
		{name: "on the branch the repository recorded", ref: &workflow.GitRef{Branch: "develop"}, want: &gl.CreatePipelineOptions{Ref: new("develop")}},
		{name: "on the merge request's source branch", ref: &workflow.GitRef{Branch: "feature", MergeRequest: 42}, want: &gl.CreatePipelineOptions{Ref: new("feature")}},
		{
			name: "after a push, in place of the push's workflow",
			ref:  &workflow.GitRef{Branch: "develop", SHA: testSHA, Event: workflow.EventPush},
			want: &gl.CreatePipelineOptions{Ref: new("develop")},
		},
		{
			name:   "with parameters as variables",
			params: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}, []string{"DRY_RUN", ""}),
			want: &gl.CreatePipelineOptions{Ref: new("main"), Variables: &[]*gl.PipelineVariableOptions{
				{Key: new("TARGET"), Value: new("staging")},
				{Key: new("DRY_RUN"), Value: new("")},
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newEngine(t)
			api.state.project = &gl.Project{ID: testProject.ID, DefaultBranch: "main"}
			if tt.ref != nil {
				recordRef(t, api, *tt.ref)
			}
			tc.MockPipelines.EXPECT().CreatePipeline(testProject.ID, tt.want, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline}, &gl.Response{}, nil)

			// Act
			_, err := api.WorkflowIsStartedOnBranch(t.Context(), tt.params)

			// Assert
			require.NoError(t, err)
			require.NoError(t, api.requireWorkflow())
			assert.Equal(t, testPipeline, api.state.pipeline)
			assert.Nil(t, api.state.trigger, "the started workflow spends the earlier event")
			assert.Equal(t, []Resource{{Kind: KindPipeline, Project: testProject.ID, ID: testPipeline}}, api.state.Resources())
		})
	}
}

func TestEngineWorkflowIsStartedOnANewBranchNotYetCreated(t *testing.T) {
	// Arrange
	// No expectations are set: the action must fail before calling GitLab.
	api, _ := newEngine(t)
	_, err := api.tree.NewBranch(t.Context(), "hecate/feature", "main")
	require.NoError(t, err)

	// Act
	_, err = api.WorkflowIsStartedOnBranch(t.Context(), nil)

	// Assert
	require.ErrorIs(t, err, worktree.ErrBranchNotCreated)
}

func TestEngineWorkflowIsStartedOnBranchRejectsATable(t *testing.T) {
	// Arrange
	api, _ := newEngine(t)

	// Act
	_, err := api.WorkflowIsStartedOnBranch(t.Context(), gherkinTable([]string{"key", "value"}))

	// Assert
	require.ErrorIs(t, err, table.ErrInvalid)
}

func TestEngineWorkflowIsStartedOnCommit(t *testing.T) {
	pushed := workflow.GitRef{Branch: "develop", SHA: testSHA, Event: workflow.EventPush}
	tests := []struct {
		name    string
		ref     *workflow.GitRef
		sha     string
		wantErr error
	}{
		{name: "the commit is the head of its branch", ref: &pushed, sha: testSHA},
		{name: "the branch moved on", ref: &pushed, sha: "another", wantErr: ErrCommitNotHead},
		{name: "no commit", ref: &workflow.GitRef{Branch: "develop"}, wantErr: ErrNoCommit},
		{name: "nothing recorded", wantErr: ErrNoCommit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newEngine(t)
			if tt.ref != nil {
				recordRef(t, api, *tt.ref)
			}
			if tt.sha != "" {
				want := &gl.CreatePipelineOptions{Ref: new("develop")}
				tc.MockPipelines.EXPECT().CreatePipeline(testProject.ID, want, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline, SHA: tt.sha}, &gl.Response{}, nil)
			}

			// Act
			_, err := api.WorkflowIsStartedOnCommit(t.Context(), nil)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.sha != "" {
				assert.Equal(t, testPipeline, api.state.pipeline)
				assert.Equal(t, []Resource{{Kind: KindPipeline, Project: testProject.ID, ID: testPipeline}}, api.state.Resources(), "recorded for cleanup either way")
			}
		})
	}
}

func TestEngineWorkflowIsStartedOnMergeRequest(t *testing.T) {
	mr := &workflow.GitRef{Branch: "feature", MergeRequest: 42}
	tests := []struct {
		name    string
		ref     *workflow.GitRef
		params  *godog.Table
		wantErr error
	}{
		{name: "the merge request's pipeline", ref: mr},
		{name: "no merge request", ref: &workflow.GitRef{Branch: "develop"}, wantErr: ErrNoMergeRequest},
		{name: "parameters", ref: mr, params: gherkinTable([]string{"name", "value"}), wantErr: ErrUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newEngine(t)
			recordRef(t, api, *tt.ref)
			if tt.wantErr == nil {
				tc.MockMergeRequests.EXPECT().CreateMergeRequestPipeline(testProject.ID, int64(42), gomock.Any()).Return(&gl.PipelineInfo{ID: testPipeline}, &gl.Response{}, nil)
			}

			// Act
			_, err := api.WorkflowIsStartedOnMergeRequest(t.Context(), tt.params)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Equal(t, testPipeline, api.state.pipeline)
			}
		})
	}
}

func TestEngineUserTriggersJob(t *testing.T) {
	deploy := func(status string) *gl.Job { return &gl.Job{ID: 5, Name: "deploy", Status: status} }
	tests := []struct {
		name     string
		job      string
		params   *godog.Table
		polls    [][]*gl.Job
		wantPlay map[int64]*gl.PlayJobOptions
		wantErr  error
	}{
		{
			name:     "the job becomes WAITING",
			job:      "deploy",
			polls:    [][]*gl.Job{{deploy("created")}, {deploy("manual")}},
			wantPlay: map[int64]*gl.PlayJobOptions{5: {}},
		},
		{
			name:   "with parameters as variables",
			job:    "deploy",
			params: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}),
			polls:  [][]*gl.Job{{deploy("manual")}},
			wantPlay: map[int64]*gl.PlayJobOptions{5: {JobVariablesAttributes: &[]*gl.JobVariableOptions{
				{Key: new("TARGET"), Value: new("staging")},
			}}},
		},
		{
			name:     "every member of a matrix job",
			job:      "deploy",
			polls:    [][]*gl.Job{{{ID: 6, Name: "deploy: [eu]", Status: "manual"}, {ID: 7, Name: "deploy: [us]", Status: "manual"}}},
			wantPlay: map[int64]*gl.PlayJobOptions{6: {}, 7: {}},
		},
		{name: "the job reaches a final status first", job: "deploy", polls: [][]*gl.Job{{deploy("skipped")}}, wantErr: workflow.ErrUnexpectedStatus},
		{name: "the job never becomes WAITING", job: "deploy", polls: [][]*gl.Job{{deploy("created")}}, wantErr: watch.ErrExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, time.Minute, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)
				for id, opts := range tt.wantPlay {
					tc.MockJobs.EXPECT().PlayJob(testProject.ID, id, opts, gomock.Any()).Return(&gl.Job{ID: id}, &gl.Response{}, nil)
				}

				// Act
				_, err := api.UserTriggersJob(ctx, tt.job, tt.params)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, testPipeline, api.state.pipeline, "triggering a job keeps the workflow")
			})
		})
	}
}
