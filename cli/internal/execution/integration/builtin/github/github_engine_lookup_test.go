package github

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/lifecycle"
)

func run(id int64, name string, created time.Time) map[string]any {
	return map[string]any{"id": id, "name": name, "workflow_id": 7, "created_at": created}
}

// Each listing of event's runs on testSHA returns the next poll, then the last one again.
func expectRuns(t *testing.T, f *mockedGitHub, event string, polls ...[]map[string]any) {
	n := 0
	f.respond("GET", "/actions/runs", func(r *http.Request) (*http.Response, error) {
		assert.Equal(t, event, r.URL.Query().Get("event"))
		assert.Equal(t, testSHA, r.URL.Query().Get("head_sha"))
		p := polls[min(n, len(polls)-1)]
		n++
		return jsonResponse(http.StatusOK, map[string]any{"total_count": len(p), "workflow_runs": p})(r)
	})
}

func TestRunFinderQueryFor(t *testing.T) {
	opened := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		ref  step.GitRef
		want runQuery
	}{
		{name: "a push, by its commit", ref: step.GitRef{Branch: "develop", SHA: testSHA, Event: step.EventPush, At: opened}, want: runQuery{event: eventPush, sha: testSHA}},
		{
			name: "a pull request event, by its commit and time",
			ref:  step.GitRef{Branch: "feature", SHA: testSHA, MergeRequest: step.MergeRequest{ID: 12}, Event: step.EventMergeRequest, At: opened},
			want: runQuery{event: eventPullRequest, sha: testSHA, after: opened},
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

func TestRunFinderFind(t *testing.T) {
	opened := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	before, after := opened.Add(-time.Minute), opened.Add(time.Minute)
	tests := []struct {
		name string
		t    runQuery
		runs []map[string]any
		want []lifecycle.RunCandidate[int64]
	}{
		{name: "every run of the commit", t: runQuery{event: eventPush, sha: testSHA}, runs: []map[string]any{run(1, "ci", before), run(2, "lint", after)}, want: []lifecycle.RunCandidate[int64]{{ID: 1, Name: "ci"}, {ID: 2, Name: "lint"}}},
		{name: "the runs since the event", t: runQuery{event: eventPullRequest, sha: testSHA, after: opened}, runs: []map[string]any{run(1, "ci", before), run(2, "ci", after)}, want: []lifecycle.RunCandidate[int64]{{ID: 2, Name: "ci"}}},
		{
			name: "the runs of the workflow dispatched",
			t:    runQuery{event: eventDispatch, sha: testSHA, workflow: 8},
			runs: []map[string]any{run(1, "ci", after), {"id": 2, "name": "ci", "workflow_id": 8, "run_number": 12, "created_at": after}},
			want: []lifecycle.RunCandidate[int64]{{ID: 2, Name: "ci", IID: 12}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newEngine(t)
			expectRuns(t, f, tt.t.event, tt.runs)

			// Act
			got, err := runFinder{e}.Find(t.Context(), tt.t)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestRunFinderFindReadsEveryPage(t *testing.T) {
	// Arrange
	e, f := newEngine(t)
	created := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	f.paged("/actions/runs", "workflow_runs", []map[string]any{run(1, "ci", created)}, []map[string]any{run(2, "lint", created)})

	// Act
	got, err := runFinder{e}.Find(t.Context(), runQuery{event: eventPush, sha: testSHA})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []lifecycle.RunCandidate[int64]{{ID: 1, Name: "ci"}, {ID: 2, Name: "lint"}}, got)
}

func TestRunFinderFindFails(t *testing.T) {
	// Arrange
	e, f := newEngine(t)
	f.on("GET", "/actions/runs", http.StatusInternalServerError, map[string]any{"message": "Server Error"})

	// Act
	_, err := runFinder{e}.Find(t.Context(), runQuery{event: eventPush, sha: testSHA})

	// Assert
	require.ErrorContains(t, err, "github: runs of push "+testSHA)
}

func TestRunFinderRecordUndoesTheRunningRun(t *testing.T) {
	run := "/actions/runs/901"
	tests := []struct {
		name    string
		setup   func(f *mockedGitHub)
		wantMsg string
	}{
		{name: "a run in progress is canceled", setup: expectCanceled},
		{
			name: "a completed run is left alone",
			setup: func(f *mockedGitHub) {
				f.on("GET", run, http.StatusOK, map[string]any{"id": testRun, "status": "completed", "conclusion": "success"})
			},
		},
		{
			name:    "the run cannot be read",
			setup:   func(f *mockedGitHub) { f.on("GET", run, http.StatusInternalServerError, failure) },
			wantMsg: "github: cancel run 901",
		},
		{
			name: "the run cannot be canceled",
			setup: func(f *mockedGitHub) {
				f.on("GET", run, http.StatusOK, map[string]any{"id": testRun, "status": "queued"})
				f.on("POST", run+"/cancel", http.StatusInternalServerError, failure)
			},
			wantMsg: "github: cancel run 901",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			e, f := newEngine(t)
			runFinder{e}.Record(testRun)
			tt.setup(f)

			// Act
			err := e.Cleanup(t.Context(), lifecycle.UndoOptions{})

			// Assert
			if tt.wantMsg == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tt.wantMsg)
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
		{name: "none, but a run appears", sentence: (*CI).NoWorkflowShouldBeTriggered, polls: [][]map[string]any{{run(testRun, "ci", time.Time{})}}, wantErr: expect.ErrNotMet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				s := openState(t)
				e, f := newEngineOn(t, s)
				require.NoError(t, s.SetGitRef(step.GitRef{Branch: "develop", SHA: testSHA, Event: step.EventPush}))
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
