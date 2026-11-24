package lifecycle

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/plugin-sdk/pkg/watch"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

var (
	errFind   = errors.New("acme: cannot list runs")
	errSealed = errors.New("the state is sealed")
)

func TestRunsUsingWorkflow(t *testing.T) {
	// Arrange
	r := newRuns(t).runs
	ctx := t.Context()
	g := mustGlob(t, "release *")

	// Act
	got, err := r.UsingWorkflow(ctx, g)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, ctx, got)
	assert.Equal(t, &g, r.using)
}

func TestRunsUsingWorkflowSelects(t *testing.T) {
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
			r := newRuns(t).runs
			use(t, r, tt.before)
			_, err := r.UsingWorkflow(t.Context(), mustGlob(t, tt.glob))
			require.NoError(t, err)

			// Act
			got := r.selects(tt.run)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

// use names the workflow glob for r, unless glob is empty.
func use[T any](t *testing.T, r *Runs[int64, T], glob string) {
	t.Helper()
	if glob == "" {
		return
	}
	_, err := r.UsingWorkflow(t.Context(), mustGlob(t, glob))
	require.NoError(t, err)
}

func TestRunsSelectsAnyRunWithNoWorkflowNamed(t *testing.T) {
	// Arrange
	r := newRuns(t).runs

	// Act
	got := r.selects("anything")

	// Assert
	assert.True(t, got)
	assert.Empty(t, r.usingText())
}

func TestRunsRequire(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*testing.T, *Runs[int64, step.GitRef], *servicemock.MockBasedEngineState)
		wantErr error
	}{
		{name: "no action yet", setup: func(*testing.T, *Runs[int64, step.GitRef], *servicemock.MockBasedEngineState) {}, wantErr: ErrNoWorkflow},
		{name: "a ref with no Git event", setup: func(_ *testing.T, _ *Runs[int64, step.GitRef], s *servicemock.MockBasedEngineState) {
			recordGitRef(s, step.GitRef{Branch: "develop"})
		}, wantErr: ErrNoWorkflow},
		{name: "a run an action started", setup: func(t *testing.T, r *Runs[int64, step.GitRef], _ *servicemock.MockBasedEngineState) {
			require.NoError(t, r.Started(testRun, "ci", ""))
		}},
		{name: "a run a start expects", setup: func(_ *testing.T, r *Runs[int64, step.GitRef], _ *servicemock.MockBasedEngineState) { r.Expect(pushed) }},
		{name: "a run a Git event caused", setup: func(_ *testing.T, _ *Runs[int64, step.GitRef], s *servicemock.MockBasedEngineState) {
			recordGitRef(s, pushed)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newRuns(t)
			r, s := fx.runs, fx.state
			tt.setup(t, r, s)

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

func TestRunsRequirePassesTheFinderError(t *testing.T) {
	// Arrange
	f := &MockBasedRunFinder{}
	f.Test(t)
	t.Cleanup(func() { f.AssertExpectations(t) })
	f.On("Require").Return(errNoProject)
	r := NewRunsWithFinder[int64, step.GitRef]("acme", f, newEngineState(t))

	// Act
	err := r.Require()

	// Assert
	require.ErrorIs(t, err, errNoProject)
}

func TestRunsStarted(t *testing.T) {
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
			fx := newRuns(t)
			r, f, s := fx.runs, fx.finder, fx.state
			use(t, r, tt.using)
			recordGitRef(s, pushed)

			// Act
			err := r.Started(testRun, tt.started, "https://ci/901")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			s.AssertCalled(t, "WithWorkflow", step.Workflow{ID: "901", URL: "https://ci/901"})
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

func TestRunsCurrent(t *testing.T) {
	tests := []struct {
		name    string
		using   string
		runs    []RunCandidate[int64]
		want    int64
		wantErr error
	}{
		{name: "the one run", runs: []RunCandidate[int64]{{ID: testRun, Name: "ci", URL: "https://ci/901"}}, want: testRun},
		{name: "none yet", wantErr: errNotYet},
		{name: "more than one", runs: []RunCandidate[int64]{{ID: 1, Name: "ci"}, {ID: 2, Name: "lint"}}, wantErr: ErrAmbiguousWorkflow},
		{name: "more than one, one of them used", using: "c*", runs: []RunCandidate[int64]{{ID: testRun, Name: "ci"}, {ID: 2, Name: "lint"}}, want: testRun},
		{name: "none of them used", using: "release", runs: []RunCandidate[int64]{{ID: 1, Name: "ci"}}, wantErr: errNotYet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newRuns(t)
			r, f, s := fx.runs, fx.finder, fx.state
			use(t, r, tt.using)
			recordGitRef(s, pushed)
			f.On("Find", mock.Anything, pushed).Return(tt.runs, nil)

			// Act
			got, err := r.Current(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			if tt.wantErr == nil {
				f.AssertCalled(t, "Record", testRun)
				s.AssertCalled(t, "WithWorkflow", step.Workflow{ID: "901", URL: urlOf(tt.runs, testRun)})
			} else {
				f.AssertNotCalled(t, "Record", mock.Anything)
				s.AssertNotCalled(t, "WithWorkflow", mock.Anything)
			}
		})
	}
}

func urlOf(runs []RunCandidate[int64], id int64) string {
	for _, r := range runs {
		if r.ID == id {
			return r.URL
		}
	}
	return ""
}

func TestRunsWorkflowThatCannotBeRecorded(t *testing.T) {
	// Arrange
	fx := newRuns(t)
	r, s := fx.runs, fx.state
	restub(&s.Mock, "WithWorkflow", mock.Anything).Return(errSealed)

	// Act
	err := r.Started(testRun, "ci", "")

	// Assert
	require.ErrorIs(t, err, errSealed)
	assert.ErrorContains(t, err, "acme: ")
}

func TestRunsCurrentLooksOnce(t *testing.T) {
	// Arrange
	fx := newRuns(t)
	r, f, s := fx.runs, fx.finder, fx.state
	recordGitRef(s, pushed)
	f.On("Find", mock.Anything, pushed).Return([]RunCandidate[int64]{{ID: testRun}}, nil).Once()
	_, err := r.Current(t.Context())
	require.NoError(t, err)

	// Act
	got, err := r.Current(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, testRun, got, "the event already followed does not reset the run")
}

func TestRunsCurrentFollowsANewEvent(t *testing.T) {
	// Arrange
	fx := newRuns(t)
	r, f, s := fx.runs, fx.finder, fx.state
	require.NoError(t, r.Started(1, "ci", ""))
	next := step.GitRef{Branch: "develop", SHA: "a1b2c3d", Event: step.EventPush}
	recordGitRef(s, next)
	f.On("Find", mock.Anything, next).Return([]RunCandidate[int64]{{ID: 2}}, nil)

	// Act
	got, err := r.Current(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, int64(2), got)
}

func TestRunsCurrentPassesTheFinderError(t *testing.T) {
	// Arrange
	fx := newRuns(t)
	r, f := fx.runs, fx.finder
	r.Expect(pushed)
	f.On("Find", mock.Anything, pushed).Return(nil, errFind)

	// Act
	_, err := r.Current(t.Context())

	// Assert
	require.ErrorIs(t, err, errFind)
	assert.NotErrorIs(t, err, watch.ErrNotYet, "a failure does not wait")
}

func TestRunsWithoutAFinderIgnoresGitEvents(t *testing.T) {
	// Arrange
	fx := newRecorded(t)
	r, s := fx.runs, fx.state
	recordGitRef(s, pushed)

	// Act
	err := r.Require()

	// Assert
	require.ErrorIs(t, err, ErrNoWorkflow, "a push starts no run")
}

func TestRunsWithoutAFinderKeepsTheStartedRun(t *testing.T) {
	// Arrange
	fx := newRecorded(t)
	r, rec, s := fx.runs, fx.recorder, fx.state
	require.NoError(t, r.Started("build-x7k2p", "build", ""))
	recordGitRef(s, pushed)

	// Act
	got, err := r.Current(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "build-x7k2p", got, "a later push does not replace it")
	rec.AssertCalled(t, "Record", "build-x7k2p")
}

func TestRunsWithoutAFinderCannotExpectARun(t *testing.T) {
	// Arrange
	r := newRecorded(t).runs
	r.Expect(NoSearch{})

	// Act
	_, err := r.Current(t.Context())

	// Assert
	require.ErrorIs(t, err, ErrNoWorkflow)
}

func TestRunsOne(t *testing.T) {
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
			r := newRuns(t).runs
			use(t, r, tt.using)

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
