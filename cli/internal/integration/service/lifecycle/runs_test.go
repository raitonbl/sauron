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

const testRun int64 = 901

var (
	errFind   = errors.New("acme: cannot list runs")
	errSealed = errors.New("the state is sealed")
	pushed    = step.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: step.EventPush}
)

// newRuns returns the Runs of a scenario whose finder can find runs, and
// searches for a Git event's run by the ref itself.
func newRuns(t *testing.T) (*Runs[int64, step.GitRef], *MockBasedRunFinder) {
	f := &MockBasedRunFinder{}
	f.Test(t)
	t.Cleanup(func() { f.AssertExpectations(t) })
	f.On("Require").Return(nil).Maybe()
	f.On("Search", mock.Anything).Return(func(ref step.GitRef) step.GitRef { return ref }).Maybe()
	f.On("Record", mock.Anything).Return().Maybe()
	return NewRunsWithFinder[int64, step.GitRef](f, newEngineState(t), RunsConfig{Prefix: "acme"}), f
}

// newEngineState returns the State of a scenario whose repository recorded no Git ref yet,
// and that takes any workflow.
func newEngineState(t *testing.T) *servicemock.MockBasedEngineState {
	s := &servicemock.MockBasedEngineState{}
	s.Test(t)
	s.On("GitRef").Return(step.GitRef{}, false).Maybe()
	s.On("WithWorkflow", mock.Anything).Return(nil).Maybe()
	return s
}

// record makes ref the repository's last Git ref.
func record[ID comparable, T any](t *testing.T, r *Runs[ID, T], ref step.GitRef) {
	t.Helper()
	s, ok := r.shared.(*servicemock.MockBasedEngineState)
	require.True(t, ok)
	for _, c := range s.ExpectedCalls {
		if c.Method == "GitRef" {
			c.ReturnArguments = mock.Arguments{ref, true}
		}
	}
}

func TestRunsUsingWorkflow(t *testing.T) {
	// Arrange
	r, _ := newRuns(t)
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
			r, _ := newRuns(t)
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
	r, _ := newRuns(t)

	// Act
	got := r.selects("anything")

	// Assert
	assert.True(t, got)
	assert.Empty(t, r.usingText())
}

func TestRunsRequire(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*testing.T, *Runs[int64, step.GitRef])
		wantErr error
	}{
		{name: "no action yet", setup: func(*testing.T, *Runs[int64, step.GitRef]) {}, wantErr: ErrNoWorkflow},
		{name: "a ref with no Git event", setup: func(t *testing.T, r *Runs[int64, step.GitRef]) {
			record(t, r, step.GitRef{Branch: "develop"})
		}, wantErr: ErrNoWorkflow},
		{name: "a run an action started", setup: func(t *testing.T, r *Runs[int64, step.GitRef]) {
			require.NoError(t, r.Started(testRun, "ci", ""))
		}},
		{name: "a run a start expects", setup: func(t *testing.T, r *Runs[int64, step.GitRef]) { r.Expect(pushed) }},
		{name: "a run a Git event caused", setup: func(t *testing.T, r *Runs[int64, step.GitRef]) { record(t, r, pushed) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, _ := newRuns(t)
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

func TestRunsRequirePassesTheFinderError(t *testing.T) {
	// Arrange
	f := &MockBasedRunFinder{}
	f.On("Require").Return(errNoProject)
	r := NewRunsWithFinder[int64, step.GitRef](f, newEngineState(t), RunsConfig{Prefix: "acme"})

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
			r, f := newRuns(t)
			use(t, r, tt.using)
			record(t, r, pushed)

			// Act
			err := r.Started(testRun, tt.started, "https://ci/901")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			r.shared.(*servicemock.MockBasedEngineState).AssertCalled(t, "WithWorkflow", step.Workflow{ID: "901", URL: "https://ci/901"}) //nolint:forcetypeassert // newRuns's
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
			r, f := newRuns(t)
			use(t, r, tt.using)
			record(t, r, pushed)
			f.On("Find", mock.Anything, pushed).Return(tt.runs, nil)

			// Act
			got, err := r.Current(t.Context())

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
			shared := r.shared.(*servicemock.MockBasedEngineState) //nolint:forcetypeassert // newRuns's
			if tt.wantErr == nil {
				f.AssertCalled(t, "Record", testRun)
				shared.AssertCalled(t, "WithWorkflow", step.Workflow{ID: "901", URL: urlOf(tt.runs, testRun)})
			} else {
				f.AssertNotCalled(t, "Record", mock.Anything)
				shared.AssertNotCalled(t, "WithWorkflow", mock.Anything)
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
	s := &servicemock.MockBasedEngineState{}
	s.On("GitRef").Return(step.GitRef{}, false)
	s.On("WithWorkflow", mock.Anything).Return(errSealed)
	f := &MockBasedRunFinder{}
	f.On("Record", mock.Anything).Return()
	r := NewRunsWithFinder[int64, step.GitRef](f, s, RunsConfig{Prefix: "acme"})

	// Act
	err := r.Started(testRun, "ci", "")

	// Assert
	require.ErrorIs(t, err, errSealed)
	assert.ErrorContains(t, err, "acme: ")
}

func TestRunsCurrentLooksOnce(t *testing.T) {
	// Arrange
	r, f := newRuns(t)
	record(t, r, pushed)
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
	r, f := newRuns(t)
	require.NoError(t, r.Started(1, "ci", ""))
	next := step.GitRef{Branch: "develop", SHA: "a1b2c3d", Event: step.EventPush}
	record(t, r, next)
	f.On("Find", mock.Anything, next).Return([]RunCandidate[int64]{{ID: 2}}, nil)

	// Act
	got, err := r.Current(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, int64(2), got)
}

func TestRunsCurrentPassesTheFinderError(t *testing.T) {
	// Arrange
	r, f := newRuns(t)
	r.Expect(pushed)
	f.On("Find", mock.Anything, pushed).Return(nil, errFind)

	// Act
	_, err := r.Current(t.Context())

	// Assert
	require.ErrorIs(t, err, errFind)
	assert.NotErrorIs(t, err, watch.ErrNotYet, "a failure does not wait")
}

// newRecorded returns the Runs of an engine that Git events never start.
func newRecorded(t *testing.T) (*Runs[string, NoSearch], *MockBasedRunRecorder) {
	rec := &MockBasedRunRecorder{}
	rec.Test(t)
	t.Cleanup(func() { rec.AssertExpectations(t) })
	rec.On("Require").Return(nil).Maybe()
	rec.On("Record", mock.Anything).Return().Maybe()
	return NewRuns[string](rec, newEngineState(t), RunsConfig{Prefix: "acme"}), rec
}

func TestRunsWithoutAFinderIgnoresGitEvents(t *testing.T) {
	// Arrange
	r, _ := newRecorded(t)
	record(t, r, pushed)

	// Act
	err := r.Require()

	// Assert
	require.ErrorIs(t, err, ErrNoWorkflow, "a push starts no run")
}

func TestRunsWithoutAFinderKeepsTheStartedRun(t *testing.T) {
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

func TestRunsWithoutAFinderCannotExpectARun(t *testing.T) {
	// Arrange
	r, _ := newRecorded(t)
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
			r, _ := newRuns(t)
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
