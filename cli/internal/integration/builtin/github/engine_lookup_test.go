package github

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/kit/runs"
	"github.com/delfimarime/hecate/cli/internal/kit/watch"
	"github.com/delfimarime/hecate/plugin-sdk/scenario"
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

func TestFinderRequire(t *testing.T) {
	tests := []struct {
		name    string
		project bool
		wantErr error
	}{
		{name: "the project is named", project: true},
		{name: "no project yet", wantErr: ErrNoProject},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, _ := newEngine(t)
			if !tt.project {
				e.state.project = nil
			}

			// Act
			err := finder{e}.Require()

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
		{name: "a push, by its commit", ref: scenario.GitRef{Branch: "develop", SHA: testSHA, Event: scenario.EventPush, At: opened}, want: trigger{event: eventPush, sha: testSHA}},
		{
			name: "a pull request event, by its commit and time",
			ref:  scenario.GitRef{Branch: "feature", SHA: testSHA, MergeRequest: scenario.MergeRequest{ID: 12}, Event: scenario.EventMergeRequest, At: opened},
			want: trigger{event: eventPullRequest, sha: testSHA, after: opened},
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

func TestFinderFind(t *testing.T) {
	opened := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	before, after := opened.Add(-time.Minute), opened.Add(time.Minute)
	tests := []struct {
		name string
		t    trigger
		runs []map[string]any
		want []runs.Run[int64]
	}{
		{name: "every run of the commit", t: trigger{event: eventPush, sha: testSHA}, runs: []map[string]any{run(1, "ci", before), run(2, "lint", after)}, want: []runs.Run[int64]{{ID: 1, Name: "ci"}, {ID: 2, Name: "lint"}}},
		{name: "the runs since the event", t: trigger{event: eventPullRequest, sha: testSHA, after: opened}, runs: []map[string]any{run(1, "ci", before), run(2, "ci", after)}, want: []runs.Run[int64]{{ID: 2, Name: "ci"}}},
		{
			name: "the runs of the workflow dispatched",
			t:    trigger{event: eventDispatch, sha: testSHA, workflow: 8},
			runs: []map[string]any{run(1, "ci", after), {"id": 2, "name": "ci", "workflow_id": 8, "created_at": after}},
			want: []runs.Run[int64]{{ID: 2, Name: "ci"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newEngine(t)
			expectRuns(t, f, tt.t.event, tt.runs)

			// Act
			got, err := finder{e}.Find(t.Context(), tt.t)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFinderFindFails(t *testing.T) {
	// Arrange
	e, f := newEngine(t)
	f.on("GET", "/actions/runs", http.StatusInternalServerError, map[string]any{"message": "Server Error"})

	// Act
	_, err := finder{e}.Find(t.Context(), trigger{event: eventPush, sha: testSHA})

	// Assert
	require.ErrorContains(t, err, "github: runs of push "+testSHA)
}

func TestFinderRecordUndoesTheRunningRun(t *testing.T) {
	run := "/actions/runs/901"
	tests := []struct {
		name    string
		setup   func(f *fakeGitHub)
		wantErr string
	}{
		{name: "a run in progress is canceled", setup: expectCanceled},
		{
			name: "a completed run is left alone",
			setup: func(f *fakeGitHub) {
				f.on("GET", run, http.StatusOK, map[string]any{"id": testRun, "status": "completed", "conclusion": "success"})
			},
		},
		{
			name:    "the run cannot be read",
			setup:   func(f *fakeGitHub) { f.on("GET", run, http.StatusInternalServerError, failure) },
			wantErr: "github: cancel run 901",
		},
		{
			name: "the run cannot be canceled",
			setup: func(f *fakeGitHub) {
				f.on("GET", run, http.StatusOK, map[string]any{"id": testRun, "status": "queued"})
				f.on("POST", run+"/cancel", http.StatusInternalServerError, failure)
			},
			wantErr: "github: cancel run 901",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newEngine(t)
			finder{e}.Record(testRun)
			tt.setup(f)

			// Act
			err := e.Cleanup(t.Context())

			// Assert
			if tt.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestEngineWorkflowShouldBeTriggered(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(*CI, context.Context) error
		polls    [][]map[string]any
		wantErr  error
	}{
		{name: "a run appears", sentence: (*CI).WorkflowShouldBeTriggered, polls: [][]map[string]any{nil, {run(testRun, "ci", time.Time{})}}},
		{name: "no run appears", sentence: (*CI).WorkflowShouldBeTriggered, polls: [][]map[string]any{nil}, wantErr: watch.ErrExpired},
		{name: "none, and no run appears", sentence: (*CI).NoWorkflowShouldBeTriggered, polls: [][]map[string]any{nil}},
		{name: "none, but a run appears", sentence: (*CI).NoWorkflowShouldBeTriggered, polls: [][]map[string]any{{run(testRun, "ci", time.Time{})}}, wantErr: ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				s := openState(t)
				e, f := newEngineOn(t, s)
				require.NoError(t, s.WithGitRef(scenario.GitRef{Branch: "develop", SHA: testSHA, Event: scenario.EventPush}))
				expectRuns(t, f, eventPush, tt.polls...)

				// Act
				err := tt.sentence(e, ctx)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if errors.Is(tt.wantErr, watch.ErrExpired) {
					assert.ErrorContains(t, err, "no workflow found yet")
				}
			})
		})
	}
}
