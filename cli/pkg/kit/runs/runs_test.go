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

	"github.com/delfimarime/hecate/cli/pkg/kit/expect"
	"github.com/delfimarime/hecate/cli/pkg/kit/pattern"
	"github.com/delfimarime/hecate/cli/pkg/kit/watch"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

const testRun int64 = 901

var (
	errNoProject = errors.New("acme: no project")
	errFind      = errors.New("acme: cannot list runs")
	pushed       = plugin.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: plugin.EventPush}
)

// newTracker returns the Tracker of a scenario whose finder can find runs, and is
// asked for a Git event's trigger by the ref itself.
func newTracker(t *testing.T) (Tracker[int64, plugin.GitRef], *MockBasedFinder) {
	f := &MockBasedFinder{}
	f.Test(t)
	t.Cleanup(func() { f.AssertExpectations(t) })
	f.On("Require").Return(nil).Maybe()
	f.On("Trigger", mock.Anything).Return(func(ref plugin.GitRef) plugin.GitRef { return ref }).Maybe()
	f.On("Record", mock.Anything).Return().Maybe()
	return New[int64, plugin.GitRef](f, newState(t), Config{Prefix: "acme"}), f
}

// newState returns the State of a scenario whose repository recorded no Git ref yet,
// and that takes any workflow.
func newState(t *testing.T) *plugin.MockBasedEngineState {
	s := &plugin.MockBasedEngineState{}
	s.Test(t)
	s.On("GitRef").Return(plugin.GitRef{}, false, nil).Maybe()
	s.On("WithWorkflow", mock.Anything).Return(nil).Maybe()
	return s
}

// record makes ref the repository's last Git ref.
func record[ID comparable, T any](t *testing.T, r Tracker[ID, T], ref plugin.GitRef) {
	t.Helper()
	s, ok := r.shared.(*plugin.MockBasedEngineState)
	require.True(t, ok)
	for _, c := range s.ExpectedCalls {
		if c.Method == "GitRef" {
			c.ReturnArguments = mock.Arguments{ref, true, nil}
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
				assert.Equal(t, tt.name, r.WorkflowName())
				assert.True(t, r.Selects("release main"))
				assert.False(t, r.Selects("build"))
			}
		})
	}
}

func TestTrackerSelectsAnyRunWithNoWorkflowNamed(t *testing.T) {
	// Arrange
	r, _ := newTracker(t)

	// Act
	got := r.Selects("anything")

	// Assert
	assert.True(t, got)
}

func TestTrackerRequire(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*testing.T, Tracker[int64, plugin.GitRef])
		wantErr error
	}{
		{name: "no action yet", setup: func(*testing.T, Tracker[int64, plugin.GitRef]) {}, wantErr: ErrNoWorkflow},
		{name: "a ref with no Git event", setup: func(t *testing.T, r Tracker[int64, plugin.GitRef]) {
			record(t, r, plugin.GitRef{Branch: "develop"})
		}, wantErr: ErrNoWorkflow},
		{name: "a run an action started", setup: func(t *testing.T, r Tracker[int64, plugin.GitRef]) { require.NoError(t, r.Started(testRun, "ci", "")) }},
		{name: "a run a start expects", setup: func(t *testing.T, r Tracker[int64, plugin.GitRef]) { require.NoError(t, r.Expect(pushed)) }},
		{name: "a run a Git event caused", setup: func(t *testing.T, r Tracker[int64, plugin.GitRef]) { record(t, r, pushed) }},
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
	r := New[int64, plugin.GitRef](f, newState(t), Config{Prefix: "acme"})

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
		{name: "another workflow", using: "release *", started: "build", wantErr: ErrOtherWorkflow},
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
			r.shared.(*plugin.MockBasedEngineState).AssertCalled(t, "WithWorkflow", plugin.Workflow{ID: "901", URL: "https://ci/901"}) //nolint:forcetypeassert // newTracker's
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
		{name: "none yet", wantErr: ErrNotYet},
		{name: "more than one", runs: []Run[int64]{{ID: 1, Name: "ci"}, {ID: 2, Name: "lint"}}, wantErr: ErrAmbiguousWorkflow},
		{name: "more than one, one of them used", using: "c*", runs: []Run[int64]{{ID: testRun, Name: "ci"}, {ID: 2, Name: "lint"}}, want: testRun},
		{name: "none of them used", using: "release", runs: []Run[int64]{{ID: 1, Name: "ci"}}, wantErr: ErrNotYet},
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
			shared := r.shared.(*plugin.MockBasedEngineState) //nolint:forcetypeassert // newTracker's
			if tt.wantErr == nil {
				f.AssertCalled(t, "Record", testRun)
				shared.AssertCalled(t, "WithWorkflow", plugin.Workflow{ID: "901", URL: urlOf(tt.runs, testRun)})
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
	s := &plugin.MockBasedEngineState{}
	s.On("GitRef").Return(plugin.GitRef{}, false, nil)
	s.On("WithWorkflow", mock.Anything).Return(plugin.ErrStateSealed)
	f := &MockBasedFinder{}
	f.On("Record", mock.Anything).Return()
	r := New[int64, plugin.GitRef](f, s, Config{Prefix: "acme"})

	// Act
	err := r.Started(testRun, "ci", "")

	// Assert
	require.ErrorIs(t, err, plugin.ErrStateSealed)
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
	next := plugin.GitRef{Branch: "develop", SHA: "a1b2c3d", Event: plugin.EventPush}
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
	require.NoError(t, r.Expect(pushed))
	f.On("Find", mock.Anything, pushed).Return(nil, errFind)

	// Act
	_, err := r.Current(t.Context())

	// Assert
	require.ErrorIs(t, err, errFind)
	assert.NotErrorIs(t, err, expect.ErrNotYet, "a failure does not wait")
}

func TestTrackerWorkflowShouldBeTriggered(t *testing.T) {
	tests := []struct {
		name    string
		negated bool
		polls   [][]Run[int64]
		wantErr error
	}{
		{name: "a run appears", polls: [][]Run[int64]{nil, {{ID: testRun}}}},
		{name: "no run appears", polls: [][]Run[int64]{nil}, wantErr: watch.ErrExpired},
		{name: "negated, no run appears", negated: true, polls: [][]Run[int64]{nil}},
		{name: "negated, a run appears", negated: true, polls: [][]Run[int64]{nil, {{ID: testRun}}}, wantErr: expect.ErrNotMet},
		{name: "more than one run", polls: [][]Run[int64]{{{ID: 1}, {ID: 2}}}, wantErr: ErrAmbiguousWorkflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inBubble(t, func(t *testing.T, ctx context.Context) {
				// Arrange
				r, f := newTracker(t)
				record(t, r, pushed)
				n := 0
				f.On("Find", mock.Anything, pushed).Return(func(context.Context, plugin.GitRef) []Run[int64] {
					p := tt.polls[min(n, len(tt.polls)-1)]
					n++
					return p
				}, nil)
				form := r
				if tt.negated {
					form = r.Negated()
				}

				// Act
				err := form.WorkflowShouldBeTriggered(ctx)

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
	// Arrange
	r, _ := newTracker(t)

	// Act
	err := r.WorkflowShouldBeTriggered(t.Context())

	// Assert
	require.ErrorIs(t, err, ErrNoWorkflow)
}

func TestTrackerNegatedSharesTheRun(t *testing.T) {
	// Arrange
	r, _ := newTracker(t)
	n := r.Negated()

	// Act
	require.NoError(t, n.Started(testRun, "ci", ""))

	// Assert
	id, known := r.Known()
	assert.True(t, known)
	assert.Equal(t, testRun, id)
	assert.False(t, r.negated, "the positive form is left as it is")
}

func TestTrackerReadsABrokenState(t *testing.T) {
	// Arrange
	f := &MockBasedFinder{}
	r := New[int64, plugin.GitRef](f, brokenState(), Config{Prefix: "acme"})

	// Act
	errs := []error{r.Require(), r.Started(1, "ci", ""), r.Expect(pushed)}

	// Assert
	for _, err := range errs {
		require.ErrorContains(t, err, "acme: read the Git ref")
	}
}

// brokenState returns a State that cannot be read.
func brokenState() *plugin.MockBasedEngineState {
	s := &plugin.MockBasedEngineState{}
	s.On("GitRef").Return(plugin.GitRef{}, false, errors.New("corrupt"))
	return s
}

// newRecorded returns the Tracker of an engine that Git events never start.
func newRecorded(t *testing.T) (Tracker[string, None], *MockBasedRecorder) {
	rec := &MockBasedRecorder{}
	rec.Test(t)
	t.Cleanup(func() { rec.AssertExpectations(t) })
	rec.On("Require").Return(nil).Maybe()
	rec.On("Record", mock.Anything).Return().Maybe()
	return New[string, None](rec, newState(t), Config{Prefix: "acme"}), rec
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
	require.NoError(t, r.Expect(None{}))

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
