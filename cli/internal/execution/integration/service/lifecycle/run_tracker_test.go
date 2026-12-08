package lifecycle

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"
	"github.com/raitonbl/sauron/plugin-sdk/step"

	servicemock "github.com/raitonbl/sauron/cli/internal/execution/integration/service/mock"
)

var (
	errFind   = errors.New("acme: cannot list runs")
	errSealed = errors.New("the state is sealed")
)

func TestRunTrackerUsingWorkflow(t *testing.T) {
	// Arrange
	r := newRunTracker(t).runs
	ctx := t.Context()
	g := mustGlob(t, "release *")

	// Act
	got, err := r.UsingWorkflow(ctx, g)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, ctx, got)
	assert.Equal(t, &g, r.workflowGlob)
}

func TestRunTrackerUsingWorkflowSelects(t *testing.T) {
	tests := []struct {
		name   string
		before string
		glob   string
		run    string
		want   bool
	}{
		{name: "an empty glob selects every run", glob: "", run: "build", want: true},
		{name: "a glob selects a run it matches", glob: "release *", run: "release main", want: true},
		{name: "a glob filters a run it does not match", glob: "release *", run: "build", want: false},
		{name: "an empty glob after a named one clears the selection", before: "release *", glob: "", run: "build", want: true},
		{name: "a glob after another replaces it", before: "release *", glob: "build", run: "build", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newRunTracker(t).runs
			useWorkflow(t, r, tt.before)
			_, err := r.UsingWorkflow(t.Context(), mustGlob(t, tt.glob))
			require.NoError(t, err)

			// Act
			got := r.selects(tt.run)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func useWorkflow[T any](t *testing.T, r *RunTracker[int64, T], glob string) {
	t.Helper()
	if glob == "" {
		return
	}
	_, err := r.UsingWorkflow(t.Context(), mustGlob(t, glob))
	require.NoError(t, err)
}

func TestRunTrackerSelectsAnyRunWithNoWorkflowNamed(t *testing.T) {
	// Arrange
	r := newRunTracker(t).runs

	// Act
	got := r.selects("anything")

	// Assert
	assert.True(t, got)
	assert.Empty(t, r.workflowGlobText())
}

func TestRunTrackerRequire(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*testing.T, *RunTracker[int64, step.GitRef], *servicemock.MockBasedEngineState)
		wantErr error
	}{
		{name: "no action yet", setup: func(*testing.T, *RunTracker[int64, step.GitRef], *servicemock.MockBasedEngineState) {}, wantErr: ErrNoWorkflow},
		{name: "a ref with no Git event", setup: func(_ *testing.T, _ *RunTracker[int64, step.GitRef], s *servicemock.MockBasedEngineState) {
			recordGitRef(s, step.GitRef{Branch: "develop"})
		}, wantErr: ErrNoWorkflow},
		{name: "a run an action started", setup: func(t *testing.T, r *RunTracker[int64, step.GitRef], _ *servicemock.MockBasedEngineState) {
			require.NoError(t, r.RunStarted(RunCandidate[int64]{ID: testRun, Name: "ci"}))
		}},
		{name: "a run a start expects", setup: func(_ *testing.T, r *RunTracker[int64, step.GitRef], _ *servicemock.MockBasedEngineState) {
			r.SearchForRun(pushedRef)
		}},
		{name: "a run a Git event caused", setup: func(_ *testing.T, _ *RunTracker[int64, step.GitRef], s *servicemock.MockBasedEngineState) {
			recordGitRef(s, pushedRef)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newRunTracker(t)
			r, s := fx.runs, fx.state
			tt.setup(t, r, s)

			// Act
			err := r.RequireRun()

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			if err != nil {
				assert.ErrorContains(t, err, "acme: ")
			}
		})
	}
}

func TestRunTrackerRequirePassesTheFinderError(t *testing.T) {
	// Arrange
	f := &MockBasedRunFinder{}
	f.Test(t)
	t.Cleanup(func() { f.AssertExpectations(t) })
	f.On("Require").Return(errNoProject)
	r := NewRunTrackerWithFinder[int64, step.GitRef]("acme", f, newEngineState(t))

	// Act
	err := r.RequireRun()

	// Assert
	require.ErrorIs(t, err, errNoProject)
}

func TestRunTrackerStarted(t *testing.T) {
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
			fx := newRunTracker(t)
			r, f, s := fx.runs, fx.finder, fx.state
			useWorkflow(t, r, tt.using)
			recordGitRef(s, pushedRef)

			// Act
			err := r.RunStarted(RunCandidate[int64]{ID: testRun, Name: tt.started, URL: "https://ci/901", IID: 12})

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			s.AssertCalled(t, "SetWorkflow", step.Workflow{ID: "901", URL: "https://ci/901", IID: 12})
			id, known := r.KnownRun()
			assert.Equal(t, testRun, id)
			assert.True(t, known)
			f.AssertCalled(t, "Record", testRun)
			require.NoError(t, r.RequireRun())
			id, _ = r.KnownRun()
			assert.Equal(t, testRun, id, "the event before the start is spent")
		})
	}
}

func TestRunTrackerCurrent(t *testing.T) {
	tests := []struct {
		name    string
		using   string
		runs    []RunCandidate[int64]
		want    int64
		wantErr error
	}{
		{name: "the one run", runs: []RunCandidate[int64]{{ID: testRun, Name: "ci", URL: "https://ci/901", IID: 12}}, want: testRun},
		{name: "none yet", wantErr: errNotYet},
		{name: "more than one", runs: []RunCandidate[int64]{{ID: 1, Name: "ci"}, {ID: 2, Name: "lint"}}, wantErr: ErrAmbiguousWorkflow},
		{name: "more than one, one of them used", using: "c*", runs: []RunCandidate[int64]{{ID: testRun, Name: "ci"}, {ID: 2, Name: "lint"}}, want: testRun},
		{name: "none of them used", using: "release", runs: []RunCandidate[int64]{{ID: 1, Name: "ci"}}, wantErr: errNotYet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newRunTracker(t)
			r, f, s := fx.runs, fx.finder, fx.state
			useWorkflow(t, r, tt.using)
			recordGitRef(s, pushedRef)
			f.On("Find", mock.Anything, pushedRef).Return(tt.runs, nil)

			// Act
			got, err := r.CurrentRun(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			if tt.wantErr == nil {
				f.AssertCalled(t, "Record", testRun)
				s.AssertCalled(t, "SetWorkflow", workflowOf(tt.runs, testRun))
			} else {
				f.AssertNotCalled(t, "Record", mock.Anything)
				s.AssertNotCalled(t, "SetWorkflow", mock.Anything)
			}
		})
	}
}

func workflowOf(runs []RunCandidate[int64], id int64) step.Workflow {
	for _, r := range runs {
		if r.ID == id {
			return step.Workflow{ID: "901", URL: r.URL, IID: r.IID}
		}
	}
	return step.Workflow{}
}

func TestRunTrackerWorkflowThatCannotBeRecorded(t *testing.T) {
	// Arrange
	fx := newRunTracker(t)
	r, s := fx.runs, fx.state
	restub(&s.Mock, "SetWorkflow", mock.Anything).Return(errSealed)

	// Act
	err := r.RunStarted(RunCandidate[int64]{ID: testRun, Name: "ci"})

	// Assert
	require.ErrorIs(t, err, errSealed)
	assert.ErrorContains(t, err, "acme: ")
}

func TestRunTrackerCurrentLooksOnce(t *testing.T) {
	// Arrange
	fx := newRunTracker(t)
	r, f, s := fx.runs, fx.finder, fx.state
	recordGitRef(s, pushedRef)
	f.On("Find", mock.Anything, pushedRef).Return([]RunCandidate[int64]{{ID: testRun}}, nil).Once()
	_, err := r.CurrentRun(t.Context())
	require.NoError(t, err)

	// Act
	got, err := r.CurrentRun(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, testRun, got, "the event already followed does not reset the run")
}

func TestRunTrackerCurrentFollowsANewEvent(t *testing.T) {
	// Arrange
	fx := newRunTracker(t)
	r, f, s := fx.runs, fx.finder, fx.state
	require.NoError(t, r.RunStarted(RunCandidate[int64]{ID: 1, Name: "ci"}))
	next := step.GitRef{Branch: "develop", SHA: "a1b2c3d", Event: step.EventPush}
	recordGitRef(s, next)
	f.On("Find", mock.Anything, next).Return([]RunCandidate[int64]{{ID: 2}}, nil)

	// Act
	got, err := r.CurrentRun(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, int64(2), got)
}

func TestRunTrackerCurrentPassesTheFinderError(t *testing.T) {
	// Arrange
	fx := newRunTracker(t)
	r, f := fx.runs, fx.finder
	r.SearchForRun(pushedRef)
	f.On("Find", mock.Anything, pushedRef).Return(nil, errFind)

	// Act
	_, err := r.CurrentRun(t.Context())

	// Assert
	require.ErrorIs(t, err, errFind)
	assert.NotErrorIs(t, err, watch.ErrNotYet, "a failure does not wait")
}

func TestRunTrackerWithoutAFinderIgnoresGitEvents(t *testing.T) {
	// Arrange
	fx := newRunTrackerWithoutFinder(t)
	r, s := fx.runs, fx.state
	recordGitRef(s, pushedRef)

	// Act
	err := r.RequireRun()

	// Assert
	require.ErrorIs(t, err, ErrNoWorkflow, "a push starts no run")
}

func TestRunTrackerWithoutAFinderKeepsTheStartedRun(t *testing.T) {
	// Arrange
	fx := newRunTrackerWithoutFinder(t)
	r, rec, s := fx.runs, fx.recorder, fx.state
	require.NoError(t, r.RunStarted(RunCandidate[string]{ID: "build-x7k2p", Name: "build"}))
	recordGitRef(s, pushedRef)

	// Act
	got, err := r.CurrentRun(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "build-x7k2p", got, "a later push does not replace it")
	rec.AssertCalled(t, "Record", "build-x7k2p")
}

func TestRunTrackerWithoutAFinderCannotExpectARun(t *testing.T) {
	// Arrange
	r := newRunTrackerWithoutFinder(t).runs
	r.SearchForRun(NoQuery{})

	// Act
	_, err := r.CurrentRun(t.Context())

	// Assert
	require.ErrorIs(t, err, ErrNoWorkflow)
}

func TestRunTrackerOne(t *testing.T) {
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
			r := newRunTracker(t).runs
			useWorkflow(t, r, tt.using)

			// Act
			got, err := r.IndexOfUsedWorkflow(tt.names)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			if errors.Is(err, ErrAmbiguousWorkflow) {
				assert.ErrorContains(t, err, `["release main" "release hotfix"]`)
			}
		})
	}
}
