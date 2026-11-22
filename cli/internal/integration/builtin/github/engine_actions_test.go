package github

import (
	"context"
	"net/http"
	"testing"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/kit/runs"
	"github.com/delfimarime/hecate/cli/internal/kit/table"
	"github.com/delfimarime/hecate/cli/internal/kit/watch"
	"github.com/delfimarime/hecate/cli/internal/kit/worktree"

	"github.com/delfimarime/hecate/plugin-sdk/notation"
	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

// workflows are the workflows of the repository.
var workflows = map[string]any{"total_count": 3, "workflows": []map[string]any{
	{"id": 7, "name": "ci", "state": "active"},
	{"id": 8, "name": "release", "state": "active"},
	{"id": 9, "name": "nightly", "state": "disabled_manually"},
}}

// expectDispatch expects a dispatch of workflow 7 on ref with inputs, answered with
// run, or with no run when run is 0.
func expectDispatch(t *testing.T, f *fakeGitHub, ref string, inputs map[string]any, run int64) {
	f.on("GET", "/actions/workflows", http.StatusOK, workflows)
	f.handle("POST", "/actions/workflows/7/dispatches", func(w http.ResponseWriter, r *http.Request) {
		var body gh.CreateWorkflowDispatchEventRequest
		decode(t, r, &body)
		assert.Equal(t, ref, body.Ref)
		assert.Equal(t, inputs, body.Inputs)
		assert.True(t, body.GetReturnRunDetails())
		if run == 0 {
			reply(w, http.StatusNoContent, nil)
			return
		}
		reply(w, http.StatusOK, map[string]any{"workflow_run_id": run})
	})
}

func TestEngineWorkflowIsStartedOnBranch(t *testing.T) {
	tests := []struct {
		name      string
		ref       *scenario.GitRef
		variables notation.Table
		want      string
		inputs    map[string]any
	}{
		{name: "on the default branch", want: "main"},
		{name: "on the branch the repository recorded", ref: &scenario.GitRef{Branch: "develop"}, want: "develop"},
		{name: "after a push, in place of the push's run", ref: &scenario.GitRef{Branch: "develop", SHA: testSHA, Event: scenario.EventPush}, want: "develop"},
		{
			name:      "with variables as inputs",
			variables: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}),
			want:      "main",
			inputs:    map[string]any{"TARGET": "staging"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			e, f := newEngineOn(t, s)
			using(t, e, "ci")
			if tt.ref != nil {
				require.NoError(t, s.WithGitRef(*tt.ref))
			}
			expectDispatch(t, f, tt.want, tt.inputs, testRun)

			// Act
			_, err := e.WorkflowIsStartedOnBranch(t.Context(), tt.variables)

			// Assert
			require.NoError(t, err)
			require.NoError(t, e.Require())
			assert.Equal(t, testRun, runOf(t, e), "the started run spends the earlier event")
			expectCanceled(f)
			require.NoError(t, e.Cleanup(t.Context()), "cleanup cancels the started run")
		})
	}
}

func TestEngineWorkflowIsStartedOnBranchWithoutTheRun(t *testing.T) {
	// Arrange
	e, f := newEngine(t)
	using(t, e, "ci")
	expectDispatch(t, f, "main", nil, 0)

	f.handle("GET", "/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, eventDispatch, r.URL.Query().Get("event"))
		assert.Equal(t, "main", r.URL.Query().Get("branch"))
		reply(w, http.StatusOK, map[string]any{"workflow_runs": []map[string]any{
			{"id": 1, "name": "ci", "workflow_id": 8, "created_at": time.Now()},
			{"id": testRun, "name": "ci", "workflow_id": 7, "created_at": time.Now()},
		}})
	})

	// Act
	_, err := e.WorkflowIsStartedOnBranch(t.Context(), notation.Table{})

	// Assert
	require.NoError(t, err)
	_, known := e.Known()
	assert.False(t, known, "the run is found later")
	got, err := e.Current(t.Context())
	require.NoError(t, err)
	assert.Equal(t, testRun, got, "the dispatched workflow's run on the branch")
}

func TestEngineWorkflowIsStartedOnBranchRejections(t *testing.T) {
	tests := []struct {
		name      string
		using     string
		setup     func(*CI, *fakeGitHub)
		variables notation.Table
		wantErr   error
	}{
		{name: "more than one workflow", setup: func(_ *CI, f *fakeGitHub) { f.on("GET", "/actions/workflows", http.StatusOK, workflows) }, wantErr: runs.ErrAmbiguousWorkflow},
		{name: "no workflow", using: "deploy", setup: func(_ *CI, f *fakeGitHub) { f.on("GET", "/actions/workflows", http.StatusOK, workflows) }, wantErr: runs.ErrNoWorkflowMatches},
		{name: "a disabled workflow", using: "nightly", setup: func(_ *CI, f *fakeGitHub) { f.on("GET", "/actions/workflows", http.StatusOK, workflows) }, wantErr: runs.ErrNoWorkflowMatches},
		{
			name:    "a new branch not yet created",
			setup:   func(e *CI, _ *fakeGitHub) { _, _ = e.NewBranch(t.Context(), "x", "main") },
			wantErr: worktree.ErrBranchNotCreated,
		},
		{name: "a bad table", setup: func(*CI, *fakeGitHub) {}, variables: gherkinTable([]string{"key", "value"}), wantErr: table.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newEngine(t)
			using(t, e, tt.using)
			tt.setup(e, f)

			// Act
			_, err := e.WorkflowIsStartedOnBranch(t.Context(), tt.variables)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestEngineWorkflowIsStartedOnCommit(t *testing.T) {
	pushed := scenario.GitRef{Branch: "develop", SHA: testSHA, Event: scenario.EventPush}
	tests := []struct {
		name    string
		ref     *scenario.GitRef
		headSHA string
		wantErr error
	}{
		{name: "the commit is the head of its branch", ref: &pushed, headSHA: testSHA},
		{name: "the branch moved on", ref: &pushed, headSHA: "another", wantErr: runs.ErrCommitNotHead},
		{name: "no commit", ref: &scenario.GitRef{Branch: "develop"}, wantErr: runs.ErrNoCommit},
		{name: "nothing recorded", wantErr: runs.ErrNoCommit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := openState(t)
			e, f := newEngineOn(t, s)
			using(t, e, "ci")
			if tt.ref != nil {
				require.NoError(t, s.WithGitRef(*tt.ref))
			}
			if tt.headSHA != "" {
				expectDispatch(t, f, "develop", nil, testRun)
				f.on("GET", "/actions/runs/901", http.StatusOK, map[string]any{"id": testRun, "head_sha": tt.headSHA})
			}

			// Act
			_, err := e.WorkflowIsStartedOnCommit(t.Context(), notation.Table{})

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.headSHA != "" {
				assert.Equal(t, testRun, runOf(t, e), "recorded for cleanup either way")
			}
		})
	}
}

func TestEngineWorkflowIsStartedOnCommitFailsToReadTheRun(t *testing.T) {
	// Arrange
	s := openState(t)
	e, f := newEngineOn(t, s)
	using(t, e, "ci")
	require.NoError(t, s.WithGitRef(scenario.GitRef{Branch: "develop", SHA: testSHA, Event: scenario.EventPush}))
	expectDispatch(t, f, "develop", nil, testRun)
	f.on("GET", "/actions/runs/901", http.StatusInternalServerError, map[string]any{"message": "Server Error"})

	// Act
	_, err := e.WorkflowIsStartedOnCommit(t.Context(), notation.Table{})

	// Assert
	require.ErrorContains(t, err, "github: run 901")
	assert.Equal(t, testRun, runOf(t, e), "recorded for cleanup")
}

func TestEngineWorkflowIsStartedOnMergeRequestIsUnsupported(t *testing.T) {
	// Arrange
	// No route is set: GitHub has no equivalent.
	e, _ := newEngine(t)

	// Act
	_, err := e.WorkflowIsStartedOnMergeRequest(t.Context())

	// Assert
	require.ErrorIs(t, err, ErrUnsupported)
}

func TestEngineUserTriggersJob(t *testing.T) {
	waiting := map[string]any{"id": 5, "name": "deploy", "status": "waiting"}
	tests := []struct {
		name      string
		variables notation.Table
		jobs      []map[string]any
		pending   []map[string]any
		wantEnvs  []int64
		wantErr   error
	}{
		{
			name:     "approves the run's pending deployments",
			jobs:     []map[string]any{waiting},
			pending:  []map[string]any{{"environment": map[string]any{"id": 11}, "current_user_can_approve": true}, {"environment": map[string]any{"id": 12}, "current_user_can_approve": false}},
			wantEnvs: []int64{11},
		},
		{name: "nothing the token can approve", jobs: []map[string]any{waiting}, pending: []map[string]any{}, wantErr: ErrNoDeployment},
		{name: "the job never waits", jobs: []map[string]any{{"id": 5, "name": "deploy", "status": "in_progress"}}, wantErr: watch.ErrExpired},
		{name: "variables", variables: gherkinTable([]string{"name", "value"}), wantErr: ErrUnsupported},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, f := newWorkflowEngine(t)
				if tt.jobs != nil {
					f.on("GET", "/actions/runs/901/jobs", http.StatusOK, map[string]any{"total_count": len(tt.jobs), "jobs": tt.jobs})
				}
				if tt.pending != nil {
					f.on("GET", "/actions/runs/901/pending_deployments", http.StatusOK, tt.pending)
				}
				if tt.wantEnvs != nil {
					f.handle("POST", "/actions/runs/901/pending_deployments", func(w http.ResponseWriter, r *http.Request) {
						var body gh.PendingDeploymentsRequest
						decode(t, r, &body)
						assert.Equal(t, tt.wantEnvs, body.EnvironmentIDs)
						assert.Equal(t, "approved", body.State)
						reply(w, http.StatusOK, []any{})
					})
				}

				// Act
				_, err := e.UserTriggersJob(ctx, "deploy", tt.variables)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
			})
		})
	}
}
