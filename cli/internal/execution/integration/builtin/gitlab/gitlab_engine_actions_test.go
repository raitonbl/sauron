package gitlab

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

func TestEngineWorkflowIsStartedOnBranch(t *testing.T) {
	tests := []struct {
		name      string
		ref       *step.GitRef
		variables []service.Variable
		want      *gl.CreatePipelineOptions
	}{
		{name: "on the default branch", want: &gl.CreatePipelineOptions{Ref: new("main")}},
		{name: "on the branch the repository recorded", ref: &step.GitRef{Branch: "develop"}, want: &gl.CreatePipelineOptions{Ref: new("develop")}},
		{name: "on the merge request's source branch", ref: &step.GitRef{Branch: "feature", MergeRequest: step.MergeRequest{ID: 42}}, want: &gl.CreatePipelineOptions{Ref: new("feature")}},
		{
			name: "after a push, in place of the push's workflow",
			ref:  &step.GitRef{Branch: "develop", SHA: testSHA, Event: step.EventPush},
			want: &gl.CreatePipelineOptions{Ref: new("develop")},
		},
		{
			name:      "with variables",
			variables: []service.Variable{{Name: "TARGET", Value: "staging"}, {Name: "DRY_RUN"}},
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
				require.NoError(t, s.SetGitRef(*tt.ref))
			}
			tc.pipelines.On("CreatePipeline", testProject.ID, tt.want, mock.Anything).Return(&gl.Pipeline{ID: testPipeline, IID: 12}, &gl.Response{}, nil).Once()

			// Act
			_, err := api.WorkflowIsStartedOnBranch(t.Context(), tt.variables)

			// Assert
			require.NoError(t, err)
			require.NoError(t, api.RequireRun())
			assert.Equal(t, testPipeline, pipelineOf(t, api), "the started workflow spends the earlier event")
			w, _ := s.Workflow()
			assert.Equal(t, int64(12), w.IID, "the pipeline's iid, with no other call")
			expectCanceled(tc)
			require.NoError(t, api.Cleanup(t.Context(), lifecycle.UndoOptions{}), "cleanup cancels the started pipeline")
		})
	}
}

func TestEngineWorkflowIsStartedOnANewBranchNotYetCreated(t *testing.T) {
	// Arrange
	// No expectations are set: the action must fail before calling GitLab.
	api, _ := newEngine(t)
	_, err := api.NewBranch(t.Context(), "sauron/feature", "main")
	require.NoError(t, err)

	// Act
	_, err = api.WorkflowIsStartedOnBranch(t.Context(), nil)

	// Assert
	require.ErrorIs(t, err, lifecycle.ErrBranchNotCreated)
}

func TestEngineWorkflowIsStartedOnCommit(t *testing.T) {
	pushed := step.GitRef{Branch: "develop", SHA: testSHA, Event: step.EventPush}
	tests := []struct {
		name    string
		sha     string
		wantErr error
	}{
		{name: "the commit is the head of its branch", sha: testSHA},
		{name: "the branch moved on", sha: "another", wantErr: lifecycle.ErrCommitNotHead},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			api, tc := newEngineOn(t, s)
			require.NoError(t, s.SetGitRef(pushed))
			want := &gl.CreatePipelineOptions{Ref: new("develop")}
			tc.pipelines.On("CreatePipeline", testProject.ID, want, mock.Anything).Return(&gl.Pipeline{ID: testPipeline, SHA: tt.sha}, &gl.Response{}, nil).Once()

			// Act
			_, err := api.WorkflowIsStartedOnCommit(t.Context(), nil)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, testPipeline, pipelineOf(t, api))
			expectCanceled(tc)
			require.NoError(t, api.Cleanup(t.Context(), lifecycle.UndoOptions{}), "undone either way")
		})
	}
}

func TestEngineWorkflowIsStartedOnCommitRejections(t *testing.T) {
	tests := []struct {
		name    string
		ref     *step.GitRef
		wantErr error
	}{
		{name: "no commit", ref: &step.GitRef{Branch: "develop"}, wantErr: lifecycle.ErrNoCommit},
		{name: "nothing recorded", wantErr: lifecycle.ErrNoCommit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No expectations are set: the action must fail before calling GitLab.
			s := openState(t)
			api, _ := newEngineOn(t, s)
			if tt.ref != nil {
				require.NoError(t, s.SetGitRef(*tt.ref))
			}

			// Act
			_, err := api.WorkflowIsStartedOnCommit(t.Context(), nil)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestEngineWorkflowIsStartedOnMergeRequest(t *testing.T) {
	// Arrange
	s := openState(t)
	api, tc := newEngineOn(t, s)
	require.NoError(t, s.SetGitRef(step.GitRef{Branch: "feature", MergeRequest: step.MergeRequest{ID: 42}}))
	tc.mergeRequests.On("CreateMergeRequestPipeline", testProject.ID, int64(42), mock.Anything).Return(&gl.PipelineInfo{ID: testPipeline, IID: 12}, &gl.Response{}, nil).Once()

	// Act
	_, err := api.WorkflowIsStartedOnMergeRequest(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, testPipeline, pipelineOf(t, api))
	w, _ := s.Workflow()
	assert.Equal(t, int64(12), w.IID)
}

func TestEngineWorkflowIsStartedOnMergeRequestRejectsNone(t *testing.T) {
	// Arrange
	// No expectations are set: the action must fail before calling GitLab.
	s := openState(t)
	api, _ := newEngineOn(t, s)
	require.NoError(t, s.SetGitRef(step.GitRef{Branch: "develop"}))

	// Act
	_, err := api.WorkflowIsStartedOnMergeRequest(t.Context())

	// Assert
	require.ErrorIs(t, err, errNoMergeRequest)
}

func TestEngineUserTriggersJob(t *testing.T) {
	deploy := func(status string) *gl.Job { return &gl.Job{ID: 5, Name: "deploy", Status: status} }
	tests := []struct {
		name      string
		job       string
		variables []service.Variable
		polls     [][]*gl.Job
		wantPlay  map[int64]*gl.PlayJobOptions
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
			variables: []service.Variable{{Name: "TARGET", Value: "staging"}},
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
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				api, tc := newWorkflowEngine(t)
				expectJobs(tc, tt.polls...)
				for id, opts := range tt.wantPlay {
					tc.jobs.On("PlayJob", testProject.ID, id, opts, mock.Anything).Return(&gl.Job{ID: id}, &gl.Response{}, nil).Once()
				}

				// Act
				_, err := api.UserTriggersJob(ctx, tt.job, tt.variables)

				// Assert
				require.NoError(t, err)
				assert.Equal(t, testPipeline, pipelineOf(t, api), "triggering a job keeps the workflow")
			})
		})
	}
}
