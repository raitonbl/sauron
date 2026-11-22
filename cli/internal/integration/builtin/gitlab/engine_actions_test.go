package gitlab

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"
	"go.uber.org/mock/gomock"

	"github.com/delfimarime/hecate/cli/internal/kit/runs"
	"github.com/delfimarime/hecate/cli/internal/kit/table"
	"github.com/delfimarime/hecate/cli/internal/kit/worktree"

	"github.com/delfimarime/hecate/plugin-sdk/notation"
	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

func TestEngineWorkflowIsStartedOnBranch(t *testing.T) {
	tests := []struct {
		name      string
		ref       *scenario.GitRef
		variables notation.Table
		want      *gl.CreatePipelineOptions
	}{
		{name: "on the default branch", want: &gl.CreatePipelineOptions{Ref: new("main")}},
		{name: "on the branch the repository recorded", ref: &scenario.GitRef{Branch: "develop"}, want: &gl.CreatePipelineOptions{Ref: new("develop")}},
		{name: "on the merge request's source branch", ref: &scenario.GitRef{Branch: "feature", MergeRequest: scenario.MergeRequest{ID: 42}}, want: &gl.CreatePipelineOptions{Ref: new("feature")}},
		{
			name: "after a push, in place of the push's workflow",
			ref:  &scenario.GitRef{Branch: "develop", SHA: testSHA, Event: scenario.EventPush},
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
			s := openState(t)
			api, tc := newEngineOn(t, s)
			api.state.project = &gl.Project{ID: testProject.ID, DefaultBranch: "main"}
			if tt.ref != nil {
				require.NoError(t, s.WithGitRef(*tt.ref))
			}
			tc.MockPipelines.EXPECT().CreatePipeline(testProject.ID, tt.want, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline}, &gl.Response{}, nil)

			// Act
			_, err := api.WorkflowIsStartedOnBranch(t.Context(), tt.variables)

			// Assert
			require.NoError(t, err)
			require.NoError(t, api.Require())
			assert.Equal(t, testPipeline, pipelineOf(t, api), "the started workflow spends the earlier event")
			expectCanceled(tc)
			require.NoError(t, api.Cleanup(t.Context()), "cleanup cancels the started pipeline")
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
	_, err = api.WorkflowIsStartedOnBranch(t.Context(), notation.Table{})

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
	pushed := scenario.GitRef{Branch: "develop", SHA: testSHA, Event: scenario.EventPush}
	tests := []struct {
		name    string
		ref     *scenario.GitRef
		sha     string
		wantErr error
	}{
		{name: "the commit is the head of its branch", ref: &pushed, sha: testSHA},
		{name: "the branch moved on", ref: &pushed, sha: "another", wantErr: runs.ErrCommitNotHead},
		{name: "no commit", ref: &scenario.GitRef{Branch: "develop"}, wantErr: runs.ErrNoCommit},
		{name: "nothing recorded", wantErr: runs.ErrNoCommit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			api, tc := newEngineOn(t, s)
			if tt.ref != nil {
				require.NoError(t, s.WithGitRef(*tt.ref))
			}
			if tt.sha != "" {
				want := &gl.CreatePipelineOptions{Ref: new("develop")}
				tc.MockPipelines.EXPECT().CreatePipeline(testProject.ID, want, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline, SHA: tt.sha}, &gl.Response{}, nil)
			}

			// Act
			_, err := api.WorkflowIsStartedOnCommit(t.Context(), notation.Table{})

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.sha != "" {
				assert.Equal(t, testPipeline, pipelineOf(t, api))
				expectCanceled(tc)
				require.NoError(t, api.Cleanup(t.Context()), "undone either way")
			}
		})
	}
}

func TestEngineWorkflowIsStartedOnMergeRequest(t *testing.T) {
	mr := &scenario.GitRef{Branch: "feature", MergeRequest: scenario.MergeRequest{ID: 42}}
	tests := []struct {
		name    string
		ref     *scenario.GitRef
		wantErr error
	}{
		{name: "the merge request's pipeline", ref: mr},
		{name: "no merge request", ref: &scenario.GitRef{Branch: "develop"}, wantErr: ErrNoMergeRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			api, tc := newEngineOn(t, s)
			require.NoError(t, s.WithGitRef(*tt.ref))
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
		variables notation.Table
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
				_, err := api.UserTriggersJob(ctx, tt.job, tt.variables)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, testPipeline, pipelineOf(t, api), "triggering a job keeps the workflow")
			})
		})
	}
}
