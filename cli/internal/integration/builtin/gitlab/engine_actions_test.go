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

	"github.com/delfimarime/hecate/cli/pkg/kit/runs"
	"github.com/delfimarime/hecate/cli/pkg/kit/table"
	"github.com/delfimarime/hecate/cli/pkg/kit/worktree"
	"github.com/delfimarime/hecate/cli/pkg/plugin"

	"github.com/delfimarime/hecate/cli/pkg/workflow"
)

func TestEngineWorkflowIsStartedOnBranch(t *testing.T) {
	tests := []struct {
		name      string
		ref       *plugin.GitRef
		variables *godog.Table
		want      *gl.CreatePipelineOptions
	}{
		{name: "on the default branch", want: &gl.CreatePipelineOptions{Ref: new("main")}},
		{name: "on the branch the repository recorded", ref: &plugin.GitRef{Branch: "develop"}, want: &gl.CreatePipelineOptions{Ref: new("develop")}},
		{name: "on the merge request's source branch", ref: &plugin.GitRef{Branch: "feature", MergeRequest: plugin.MergeRequest{ID: 42}}, want: &gl.CreatePipelineOptions{Ref: new("feature")}},
		{
			name: "after a push, in place of the push's workflow",
			ref:  &plugin.GitRef{Branch: "develop", SHA: testSHA, Event: plugin.EventPush},
			want: &gl.CreatePipelineOptions{Ref: new("develop")},
		},
		{
			name:      "with variables",
			variables: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}, []string{"DRY_RUN", ""}),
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
			_, err := api.startOnBranch(t.Context(), tt.variables)

			// Assert
			require.NoError(t, err)
			require.NoError(t, api.Require())
			assert.Equal(t, testPipeline, pipelineOf(t, api), "the started workflow spends the earlier event")
			assert.Equal(t, []Resource{{Kind: KindPipeline, Project: testProject.ID, ID: testPipeline}}, api.state.Resources())
		})
	}
}

func TestEngineWorkflowIsStartedOnANewBranchNotYetCreated(t *testing.T) {
	// Arrange
	// No expectations are set: the action must fail before calling GitLab.
	api, _ := newEngine(t)
	_, err := api.NewBranch(t.Context(), "hecate/feature", "main")
	require.NoError(t, err)

	// Act
	_, err = api.WorkflowIsStartedOnBranch(t.Context())

	// Assert
	require.ErrorIs(t, err, worktree.ErrBranchNotCreated)
}

func TestEngineWorkflowIsStartedOnBranchRejectsATable(t *testing.T) {
	// Arrange
	api, _ := newEngine(t)

	// Act
	_, err := api.WorkflowIsStartedOnBranchWithVariables(t.Context(), gherkinTable([]string{"key", "value"}))

	// Assert
	require.ErrorIs(t, err, table.ErrInvalid)
}

func TestEngineWorkflowIsStartedOnCommit(t *testing.T) {
	pushed := plugin.GitRef{Branch: "develop", SHA: testSHA, Event: plugin.EventPush}
	tests := []struct {
		name    string
		ref     *plugin.GitRef
		sha     string
		wantErr error
	}{
		{name: "the commit is the head of its branch", ref: &pushed, sha: testSHA},
		{name: "the branch moved on", ref: &pushed, sha: "another", wantErr: runs.ErrCommitNotHead},
		{name: "no commit", ref: &plugin.GitRef{Branch: "develop"}, wantErr: runs.ErrNoCommit},
		{name: "nothing recorded", wantErr: runs.ErrNoCommit},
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
			_, err := api.WorkflowIsStartedOnCommit(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.sha != "" {
				assert.Equal(t, testPipeline, pipelineOf(t, api))
				assert.Equal(t, []Resource{{Kind: KindPipeline, Project: testProject.ID, ID: testPipeline}}, api.state.Resources(), "recorded for cleanup either way")
			}
		})
	}
}

func TestEngineWorkflowIsStartedOnMergeRequest(t *testing.T) {
	mr := &plugin.GitRef{Branch: "feature", MergeRequest: plugin.MergeRequest{ID: 42}}
	tests := []struct {
		name    string
		ref     *plugin.GitRef
		wantErr error
	}{
		{name: "the merge request's pipeline", ref: mr},
		{name: "no merge request", ref: &plugin.GitRef{Branch: "develop"}, wantErr: ErrNoMergeRequest},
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
			_, err := api.WorkflowIsStartedOnMergeRequest(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Equal(t, testPipeline, pipelineOf(t, api))
			}
		})
	}
}

func TestEngineUserTriggersJob(t *testing.T) {
	deploy := func(status string) *gl.Job { return &gl.Job{ID: 5, Name: "deploy", Status: status} }
	tests := []struct {
		name      string
		job       string
		variables *godog.Table
		polls     [][]*gl.Job
		wantPlay  map[int64]*gl.PlayJobOptions
		wantErr   error
	}{
		{
			name:     "the job becomes WAITING",
			job:      "deploy",
			polls:    [][]*gl.Job{{deploy("created")}, {deploy("manual")}},
			wantPlay: map[int64]*gl.PlayJobOptions{5: {}},
		},
		{
			name:      "with variables",
			job:       "deploy",
			variables: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}),
			polls:     [][]*gl.Job{{deploy("manual")}},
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
				_, err := triggerJob(ctx, api, tt.job, tt.variables)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, testPipeline, pipelineOf(t, api), "triggering a job keeps the workflow")
			})
		})
	}
}

// triggerJob triggers job through the sentence a scenario would use: the one with the
// variables table when there is one.
func triggerJob(ctx context.Context, e workflow.Engine, job string, variables *godog.Table) (context.Context, error) {
	if variables == nil {
		return e.UserTriggersJob(ctx, job)
	}
	return e.UserTriggersJobWithVariables(ctx, job, variables)
}
