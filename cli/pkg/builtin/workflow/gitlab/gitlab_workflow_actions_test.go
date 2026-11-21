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

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/table"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

func TestGitlabAPIWorkflowIsStarted(t *testing.T) {
	tests := []struct {
		name   string
		branch *workBranch
		mr     *gl.MergeRequest
		params *godog.Table
		want   *gl.CreatePipelineOptions
	}{
		{name: "on the default branch", want: &gl.CreatePipelineOptions{Ref: gl.Ptr("main")}},
		{name: "on the branch the context names", branch: &workBranch{name: "develop"}, want: &gl.CreatePipelineOptions{Ref: gl.Ptr("develop")}},
		{name: "on the merge request's source branch", mr: openMR(42, "feature"), want: &gl.CreatePipelineOptions{Ref: gl.Ptr("feature")}},
		{
			name:   "with parameters as variables",
			params: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}, []string{"DRY_RUN", ""}),
			want: &gl.CreatePipelineOptions{Ref: gl.Ptr("main"), Variables: &[]*gl.PipelineVariableOptions{
				{Key: gl.Ptr("TARGET"), Value: gl.Ptr("staging")},
				{Key: gl.Ptr("DRY_RUN"), Value: gl.Ptr("")},
			}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newProjectAPI(t)
			api.state.project = &gl.Project{ID: testProject.ID, DefaultBranch: "main"}
			api.state.branch = tt.branch
			api.state.mergeRequest = tt.mr
			api.expectWorkflow(trigger{sha: "an earlier action"})
			tc.MockPipelines.EXPECT().CreatePipeline(testProject.ID, tt.want, gomock.Any()).Return(&gl.Pipeline{ID: testPipeline}, &gl.Response{}, nil)

			// Act
			_, err := api.WorkflowIsStarted(t.Context(), tt.params)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, testPipeline, api.state.pipeline)
			assert.Nil(t, api.state.trigger, "the started workflow replaces the earlier action's")
			assert.Equal(t, []Resource{{Kind: KindPipeline, Project: testProject.ID, ID: testPipeline}}, api.state.Resources())
		})
	}
}

func TestGitlabAPIWorkflowIsStartedOnANewBranchNotYetCreated(t *testing.T) {
	// Arrange
	// No expectations are set: the action must fail before calling GitLab.
	api, _ := newProjectAPI(t)
	api.state.branch = &workBranch{name: "hecate/feature", base: "main"}

	// Act
	_, err := api.WorkflowIsStarted(t.Context(), nil)

	// Assert
	require.ErrorIs(t, err, ErrBranchNotCreated)
}

func TestGitlabAPIWorkflowIsStartedRejectsATable(t *testing.T) {
	// Arrange
	api, _ := newProjectAPI(t)

	// Act
	_, err := api.WorkflowIsStarted(t.Context(), gherkinTable([]string{"key", "value"}))

	// Assert
	require.ErrorIs(t, err, table.ErrInvalid)
}

func TestGitlabAPINewWorkflowIsRequestedForMergeRequest(t *testing.T) {
	mr := &gl.MergeRequest{BasicMergeRequest: gl.BasicMergeRequest{IID: 42}}
	tests := []struct {
		name    string
		mr      *gl.MergeRequest
		params  *godog.Table
		wantErr error
	}{
		{name: "the merge request's pipeline", mr: mr},
		{name: "no merge request", wantErr: ErrNoMergeRequest},
		{name: "parameters", mr: mr, params: gherkinTable([]string{"name", "value"}), wantErr: ErrUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			api, tc := newProjectAPI(t)
			api.state.mergeRequest = tt.mr
			if tt.wantErr == nil {
				tc.MockMergeRequests.EXPECT().CreateMergeRequestPipeline(testProject.ID, int64(42), gomock.Any()).Return(&gl.PipelineInfo{ID: testPipeline}, &gl.Response{}, nil)
			}

			// Act
			_, err := api.NewWorkflowIsRequestedForMergeRequest(t.Context(), tt.params)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Equal(t, testPipeline, api.state.pipeline)
			}
		})
	}
}

func TestGitlabAPIUserTriggersJob(t *testing.T) {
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
				{Key: gl.Ptr("TARGET"), Value: gl.Ptr("staging")},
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
				api, tc := newWorkflowAPI(t)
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
