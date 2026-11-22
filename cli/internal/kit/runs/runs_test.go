package runs

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/kit/expect"
	"github.com/delfimarime/hecate/cli/internal/kit/watch"
	workflowmock "github.com/delfimarime/hecate/cli/internal/workflow/mock"
	"github.com/delfimarime/hecate/plugin-sdk/pattern"
	"github.com/delfimarime/hecate/plugin-sdk/scenario"
)

const testRun int64 = 901

var (
	errNoProject = errors.New("acme: no project")
	errFind      = errors.New("acme: cannot list runs")
	pushed       = scenario.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: scenario.EventPush}
)

// newTracker returns the Tracker of a scenario whose finder can find runs, and is
// asked for a Git event's trigger by the ref itself.
func newTracker(t *testing.T) (*Tracker[int64, scenario.GitRef], *MockBasedFinder) {
	f := &MockBasedFinder{}
	f.Test(t)
	t.Cleanup(func() { f.AssertExpectations(t) })
	f.On("Require").Return(nil).Maybe()
	f.On("Trigger", mock.Anything).Return(func(ref scenario.GitRef) scenario.GitRef { return ref }).Maybe()
	f.On("Record", mock.Anything).Return().Maybe()
	return NewWithFinder[int64, scenario.GitRef](f, newState(t), Config{Prefix: "acme"}), f
}

// newState returns the State of a scenario whose repository recorded no Git ref yet,
// and that takes any workflow.
func newState(t *testing.T) *workflowmock.MockBasedEngineState {
	s := &workflowmock.MockBasedEngineState{}
	s.Test(t)
	s.On("GitRef").Return(scenario.GitRef{}, false).Maybe()
	s.On("WithWorkflow", mock.Anything).Return(nil).Maybe()
	return s
}

// record makes ref the repository's last Git ref.
func record[ID comparable, T any](t *testing.T, r *Tracker[ID, T], ref scenario.GitRef) {
	t.Helper()
	s, ok := r.shared.(*workflowmock.MockBasedEngineState)
	require.True(t, ok)
	for _, c := range s.ExpectedCalls {
		if c.Method == "GitRef" {
			c.ReturnArguments = mock.Arguments{ref, true}
		}
	}
}

// inBubble runs f on a fake clock, with a ctx that ends after a minute.
func inBubble(t *testing.T, f func(t *testing.T, ctx context.Context)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		f(t, ctx)
	})
}

func TestTrackerUsingWorkflow(t *testing.T) {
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
			r, _ := newTracker(t)
			ctx := t.Context()

			// Act
			got, err := r.UsingWorkflow(ctx, tt.name)

			// Assert
			assert.Equal(t, ctx, got)
			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantErr == nil {
				assert.Equal(t, tt.name, r.workflowName)
				assert.True(t, r.selects("release main"))
				assert.False(t, r.selects("build"))
			}
		})
	}
}

func TestTrackerSelectsAnyRunWithNoWorkflowNamed(t *testing.T) {
	// Arrange
	r, _ := newTracker(t)

	// Act
	got := r.selects("anything")

	// Assert
	assert.True(t, got)
}

func TestTrackerRequire(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*testing.T, *Tracker[int64, scenario.GitRef])
		wantErr error
	}{
		{name: "no action yet", setup: func(*testing.T, *Tracker[int64, scenario.GitRef]) {}, wantErr: ErrNoWorkflow},
		{name: "a ref with no Git event", setup: func(t *testing.T, r *Tracker[int64, scenario.GitRef]) {
			record(t, r, scenario.GitRef{Branch: "develop"})
		}, wantErr: ErrNoWorkflow},
		{name: "a run an action started", setup: func(t *testing.T, r *Tracker[int64, scenario.GitRef]) {
			require.NoError(t, r.Started(testRun, "ci", ""))
		}},
		{name: "a run a start expects", setup: func(t *testing.T, r *Tracker[int64, scenario.GitRef]) { r.Expect(pushed) }},
		{name: "a run a Git event caused", setup: func(t *testing.T, r *Tracker[int64, scenario.GitRef]) { record(t, r, pushed) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newTracker(t)
			tt.setup(t, r)

			// Act
			err := r.Require()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if err != nil {
				assert.ErrorContains(t, err, "acme: ")
			}
		})
	}
}

func TestTrackerRequirePassesTheFinderError(t *testing.T) {
	// Arrange
	f := &MockBasedFinder{}
	f.On("Require").Return(errNoProject)
	r := NewWithFinder[int64, scenario.GitRef](f, newState(t), Config{Prefix: "acme"})

	// Act
	err := r.Require()

	// Assert
	require.ErrorIs(t, err, errNoProject)
}

func TestTrackerStarted(t *testing.T) {
	tests := []struct {
		name    string
		using   string
		started string
		wantErr error
	}{
		{name: "no workflow named", started: "anything"},
		{name: "the workflow named", using: "release *", started: "release main"},
		{name: "another workflow", using: "release *", started: "build", wantErr: errOtherWorkflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newTracker(t)
			_, err := r.UsingWorkflow(t.Context(), tt.using+"")
			require.NoError(t, err)
			record(t, r, pushed)

			// Act
			err = r.Started(testRun, tt.started, "https://ci/901")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			r.shared.(*workflowmock.MockBasedEngineState).AssertCalled(t, "WithWorkflow", scenario.Workflow{ID: "901", URL: "https://ci/901"}) //nolint:forcetypeassert // newTracker's
			id, known := r.Known()
			assert.Equal(t, testRun, id)
			assert.True(t, known)
			f.AssertCalled(t, "Record", testRun)
			require.NoError(t, r.Require())
			id, _ = r.Known()
			assert.Equal(t, testRun, id, "the event before the start is spent")
		})
	}
}

func TestTrackerCurrent(t *testing.T) {
	tests := []struct {
		name    string
		using   string
		runs    []Run[int64]
		want    int64
		wantErr error
	}{
		{name: "the one run", runs: []Run[int64]{{ID: testRun, Name: "ci", URL: "https://ci/901"}}, want: testRun},
		{name: "none yet", wantErr: errNotYet},
		{name: "more than one", runs: []Run[int64]{{ID: 1, Name: "ci"}, {ID: 2, Name: "lint"}}, wantErr: ErrAmbiguousWorkflow},
		{name: "more than one, one of them used", using: "c*", runs: []Run[int64]{{ID: testRun, Name: "ci"}, {ID: 2, Name: "lint"}}, want: testRun},
		{name: "none of them used", using: "release", runs: []Run[int64]{{ID: 1, Name: "ci"}}, wantErr: errNotYet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, f := newTracker(t)
			_, err := r.UsingWorkflow(t.Context(), tt.using+"")
			require.NoError(t, err)
			record(t, r, pushed)
			f.On("Find", mock.Anything, pushed).Return(tt.runs, nil)

			// Act
			got, err := r.Current(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			shared := r.shared.(*workflowmock.MockBasedEngineState) //nolint:forcetypeassert // newTracker's
			if tt.wantErr == nil {
				f.AssertCalled(t, "Record", testRun)
				shared.AssertCalled(t, "WithWorkflow", scenario.Workflow{ID: "901", URL: urlOf(tt.runs, testRun)})
			} else {
				f.AssertNotCalled(t, "Record", mock.Anything)
				shared.AssertNotCalled(t, "WithWorkflow", mock.Anything)
			}
		})
	}
}

func urlOf(runs []Run[int64], id int64) string {
	for _, r := range runs {
		if r.ID == id {
			return r.URL
		}
	}
	return ""
}

func TestTrackerWorkflowThatCannotBeRecorded(t *testing.T) {
	// Arrange
	s := &workflowmock.MockBasedEngineState{}
	s.On("GitRef").Return(scenario.GitRef{}, false)
	s.On("WithWorkflow", mock.Anything).Return(scenario.ErrStateSealed)
	f := &MockBasedFinder{}
	f.On("Record", mock.Anything).Return()
	r := NewWithFinder[int64, scenario.GitRef](f, s, Config{Prefix: "acme"})

	// Act
	err := r.Started(testRun, "ci", "")

	// Assert
	require.ErrorIs(t, err, scenario.ErrStateSealed)
	assert.ErrorContains(t, err, "acme: ")
}

func TestTrackerCurrentLooksOnce(t *testing.T) {
	// Arrange
	r, f := newTracker(t)
	record(t, r, pushed)
	f.On("Find", mock.Anything, pushed).Return([]Run[int64]{{ID: testRun}}, nil).Once()
	_, err := r.Current(t.Context())
	require.NoError(t, err)

	// Act
	got, err := r.Current(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, testRun, got, "the event already followed does not reset the run")
}

func TestTrackerCurrentFollowsANewEvent(t *testing.T) {
	// Arrange
	r, f := newTracker(t)
	require.NoError(t, r.Started(1, "ci", ""))
	next := scenario.GitRef{Branch: "develop", SHA: "a1b2c3d", Event: scenario.EventPush}
	record(t, r, next)
	f.On("Find", mock.Anything, next).Return([]Run[int64]{{ID: 2}}, nil)

	// Act
	got, err := r.Current(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, int64(2), got)
}

func TestTrackerCurrentPassesTheFinderError(t *testing.T) {
	// Arrange
	r, f := newTracker(t)
	r.Expect(pushed)
	f.On("Find", mock.Anything, pushed).Return(nil, errFind)

	// Act
	_, err := r.Current(t.Context())

	// Assert
	require.ErrorIs(t, err, errFind)
	assert.NotErrorIs(t, err, expect.ErrNotYet, "a failure does not wait")
}

func TestTrackerWorkflowShouldBeTriggered(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(*Tracker[int64, scenario.GitRef], context.Context) error
		polls    [][]Run[int64]
		wantErr  error
	}{
		{name: "a run appears", sentence: (*Tracker[int64, scenario.GitRef]).WorkflowShouldBeTriggered, polls: [][]Run[int64]{nil, {{ID: testRun}}}},
		{name: "no run appears", sentence: (*Tracker[int64, scenario.GitRef]).WorkflowShouldBeTriggered, polls: [][]Run[int64]{nil}, wantErr: watch.ErrExpired},
		{name: "more than one run", sentence: (*Tracker[int64, scenario.GitRef]).WorkflowShouldBeTriggered, polls: [][]Run[int64]{{{ID: 1}, {ID: 2}}}, wantErr: ErrAmbiguousWorkflow},
		{name: "none, and no run appears", sentence: (*Tracker[int64, scenario.GitRef]).NoWorkflowShouldBeTriggered, polls: [][]Run[int64]{nil}},
		{name: "none, but a run appears", sentence: (*Tracker[int64, scenario.GitRef]).NoWorkflowShouldBeTriggered, polls: [][]Run[int64]{nil, {{ID: testRun}}}, wantErr: expect.ErrNotMet},
		{name: "none, but more than one run", sentence: (*Tracker[int64, scenario.GitRef]).NoWorkflowShouldBeTriggered, polls: [][]Run[int64]{{{ID: 1}, {ID: 2}}}, wantErr: ErrAmbiguousWorkflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				r, f := newTracker(t)
				record(t, r, pushed)
				n := 0
				f.On("Find", mock.Anything, pushed).Return(func(context.Context, scenario.GitRef) []Run[int64] {
					p := tt.polls[min(n, len(tt.polls)-1)]
					n++
					return p
				}, nil)

				// Act
				err := tt.sentence(r, ctx)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if errors.Is(tt.wantErr, watch.ErrExpired) {
					assert.ErrorContains(t, err, "acme: ")
					assert.ErrorContains(t, err, "no workflow found yet")
				}
			})
		})
	}
}

func TestTrackerWorkflowShouldBeTriggeredRequiresAnAction(t *testing.T) {
	tests := []struct {
		name     string
		sentence func(*Tracker[int64, scenario.GitRef], context.Context) error
	}{
		{name: "a workflow", sentence: (*Tracker[int64, scenario.GitRef]).WorkflowShouldBeTriggered},
		{name: "no workflow", sentence: (*Tracker[int64, scenario.GitRef]).NoWorkflowShouldBeTriggered},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newTracker(t)

			// Act
			err := tt.sentence(r, t.Context())

			// Assert
			require.ErrorIs(t, err, ErrNoWorkflow)
		})
	}
}

// newRecorded returns the Tracker of an engine that Git events never start.
func newRecorded(t *testing.T) (*Tracker[string, None], *MockBasedRecorder) {
	rec := &MockBasedRecorder{}
	rec.Test(t)
	t.Cleanup(func() { rec.AssertExpectations(t) })
	rec.On("Require").Return(nil).Maybe()
	rec.On("Record", mock.Anything).Return().Maybe()
	return New[string](rec, newState(t), Config{Prefix: "acme"}), rec
}

func TestTrackerWithoutAFinderIgnoresGitEvents(t *testing.T) {
	// Arrange
	r, _ := newRecorded(t)
	record(t, r, pushed)

	// Act
	err := r.Require()

	// Assert
	require.ErrorIs(t, err, ErrNoWorkflow, "a push starts no run")
}

func TestTrackerWithoutAFinderKeepsTheStartedRun(t *testing.T) {
	// Arrange
	r, rec := newRecorded(t)
	require.NoError(t, r.Started("build-x7k2p", "build", ""))
	record(t, r, pushed)

	// Act
	got, err := r.Current(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "build-x7k2p", got, "a later push does not replace it")
	rec.AssertCalled(t, "Record", "build-x7k2p")
}

func TestTrackerWithoutAFinderCannotExpectARun(t *testing.T) {
	// Arrange
	r, _ := newRecorded(t)
	r.Expect(None{})

	// Act
	_, err := r.Current(t.Context())

	// Assert
	require.ErrorIs(t, err, ErrNoWorkflow)
}

func TestTrackerOne(t *testing.T) {
	tests := []struct {
		name    string
		using   string
		names   []string
		want    int
		wantErr error
	}{
		{name: "the only one", names: []string{"ci"}},
		{name: "the one named", using: "release *", names: []string{"ci", "release main"}, want: 1},
		{name: "none named", using: "deploy", names: []string{"ci"}, wantErr: ErrNoWorkflowMatches},
		{name: "nothing at all", wantErr: ErrNoWorkflowMatches},
		{name: "several named", using: "release *", names: []string{"release main", "ci", "release hotfix"}, wantErr: ErrAmbiguousWorkflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newTracker(t)
			_, err := r.UsingWorkflow(t.Context(), tt.using+"")
			require.NoError(t, err)

			// Act
			got, err := r.One(tt.names)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			if errors.Is(err, ErrAmbiguousWorkflow) {
				assert.ErrorContains(t, err, `["release main" "release hotfix"]`)
			}
		})
	}
}
