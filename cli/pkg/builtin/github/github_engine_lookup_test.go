package github

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/pattern"
	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/watch"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

// run is a workflow run as GitHub lists it.
func run(id int64, name string, created time.Time) map[string]any {
	return map[string]any{"id": id, "name": name, "workflow_id": 7, "created_at": created}
}

// expectRuns makes each listing of the runs of event on testSHA return the next poll,
// then the last one again.
func expectRuns(t *testing.T, f *fakeGitHub, event string, polls ...[]map[string]any) {
	n := 0
	f.handle("GET", "/actions/runs", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, event, r.URL.Query().Get("event"))
		assert.Equal(t, testSHA, r.URL.Query().Get("head_sha"))
		p := polls[min(n, len(polls)-1)]
		n++
		reply(w, http.StatusOK, map[string]any{"total_count": len(p), "workflow_runs": p})
	})
}

func TestEngineRequireWorkflow(t *testing.T) {
	tests := []struct {
		name    string
		project bool
		run     int64
		ref     *workflow.GitRef
		wantErr error
	}{
		{name: "no project yet", run: testRun, wantErr: ErrNoProject},
		{name: "no action yet", project: true, wantErr: ErrNoWorkflow},
		{name: "a ref with no Git event", project: true, ref: &workflow.GitRef{Branch: "develop"}, wantErr: ErrNoWorkflow},
		{name: "a run the action returned", project: true, run: testRun},
		{name: "a run a push caused", project: true, ref: &workflow.GitRef{Branch: "develop", SHA: testSHA, Event: workflow.EventPush}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, _ := newEngine(t)
			if !tt.project {
				e.state.project = nil
			}
			e.state.run = tt.run
			if tt.ref != nil {
				recordRef(t, e, *tt.ref)
			}

			// Act
			err := e.requireWorkflow()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestEngineWorkflowFindsTheRun(t *testing.T) {
	opened := time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	before, after := opened.Add(-time.Minute), opened.Add(time.Minute)
	tests := []struct {
		name    string
		event   workflow.Event
		using   string
		runs    []map[string]any
		wantRun int64
		wantErr error
	}{
		{name: "the push run", event: workflow.EventPush, runs: []map[string]any{run(testRun, "ci", before)}, wantRun: testRun},
		{name: "none yet", event: workflow.EventPush, wantErr: errWorkflowNotYet},
		{name: "more than one", event: workflow.EventPush, runs: []map[string]any{run(1, "ci", after), run(2, "lint", after)}, wantErr: ErrAmbiguousWorkflow},
		{name: "more than one, one of them used", event: workflow.EventPush, using: "c*", runs: []map[string]any{run(testRun, "ci", after), run(2, "lint", after)}, wantRun: testRun},
		{name: "the pull request run after the event", event: workflow.EventMergeRequest, runs: []map[string]any{run(1, "ci", before), run(testRun, "ci", after)}, wantRun: testRun},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newEngine(t)
			e.state.workflowName = tt.using
			recordRef(t, e, workflow.GitRef{Branch: "develop", SHA: testSHA, MergeRequest: 3, Event: tt.event, At: opened})
			event := eventPush
			if tt.event == workflow.EventMergeRequest {
				event = eventPullRequest
			}
			expectRuns(t, f, event, tt.runs)

			// Act
			got, err := e.workflow(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantRun, got)
			if tt.wantErr == nil {
				assert.Nil(t, e.state.trigger, "the trigger is spent once the run is found")
				assert.Equal(t, []Resource{{Kind: KindWorkflowRun, Owner: testOwner, Name: testName, ID: testRun}}, e.state.Resources())
			}
		})
	}
}

func TestEngineFollowsAGitEventOnce(t *testing.T) {
	// Arrange
	e, f := newEngine(t)
	recordRef(t, e, workflow.GitRef{Branch: "develop", SHA: testSHA, Event: workflow.EventPush})
	expectRuns(t, f, eventPush, []map[string]any{run(testRun, "ci", time.Time{})})
	_, err := e.workflow(t.Context())
	require.NoError(t, err)

	// Act
	err = e.requireWorkflow()

	// Assert
	require.NoError(t, err)
	assert.Equal(t, testRun, e.state.run, "the event already followed does not reset the run")
}

func TestEngineWorkflowShouldBeTriggered(t *testing.T) {
	tests := []struct {
		name    string
		negated bool
		polls   [][]map[string]any
		wantErr error
	}{
		{name: "a run appears", polls: [][]map[string]any{nil, {run(testRun, "ci", time.Time{})}}},
		{name: "no run appears", polls: [][]map[string]any{nil}, wantErr: watch.ErrExpired},
		{name: "negated, no run appears", negated: true, polls: [][]map[string]any{nil}},
		{name: "negated, a run appears", negated: true, polls: [][]map[string]any{{run(testRun, "ci", time.Time{})}}, wantErr: ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				e, f := newEngine(t)
				recordRef(t, e, workflow.GitRef{Branch: "develop", SHA: testSHA, Event: workflow.EventPush})
				expectRuns(t, f, eventPush, tt.polls...)
				var form workflow.NegatedGitEngine = e
				if tt.negated {
					form = e.NotGit()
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

func TestEngineUsingWorkflow(t *testing.T) {
	tests := []struct {
		name    string
		wantErr error
	}{
		{name: "release *"},
		{name: "release [0-9]", wantErr: pattern.ErrUnsupportedPattern},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, _ := newEngine(t)

			// Act
			_, err := e.UsingWorkflow(t.Context(), tt.name)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Equal(t, tt.name, e.state.workflowName)
			}
		})
	}
}
