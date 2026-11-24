package lifecycle

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

const testRun int64 = 901

var (
	errBoom      = errors.New("boom")
	errNoProject = errors.New("acme: no project")
	at           = time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	made         = Commit{SHA: "4f2a9c1", At: at}
	staged       = []Change{{Path: "VERSION", Content: "1.0.0"}}
	pushed       = step.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: step.EventPush}
)

func mustGlob(t *testing.T, s string) step.Glob {
	t.Helper()
	g, err := step.ParseGlob(s)
	require.NoError(t, err)
	return g
}

// newRepositoryState returns the State of a scenario that takes any Git ref.
func newRepositoryState(t *testing.T) *servicemock.MockBasedRepositoryState {
	s := &servicemock.MockBasedRepositoryState{}
	s.Test(t)
	t.Cleanup(func() { s.AssertExpectations(t) })
	s.On("WithGitRef", mock.Anything).Return(nil).Maybe()
	return s
}

// newEngineState returns the State of a scenario whose repository recorded no Git ref yet,
// and that takes any workflow.
func newEngineState(t *testing.T) *servicemock.MockBasedEngineState {
	s := &servicemock.MockBasedEngineState{}
	s.Test(t)
	t.Cleanup(func() { s.AssertExpectations(t) })
	s.On("GitRef").Return(step.GitRef{}, false).Maybe()
	s.On("WithWorkflow", mock.Anything).Return(nil).Maybe()
	return s
}

// restub replaces the stubs of method with a new one, to set up what the fixture stubbed.
func restub(m *mock.Mock, method string, args ...any) *mock.Call {
	m.ExpectedCalls = slices.DeleteFunc(m.ExpectedCalls, func(c *mock.Call) bool { return c.Method == method })
	return m.On(method, args...)
}

// recordGitRef makes ref the repository's last Git ref.
func recordGitRef(s *servicemock.MockBasedEngineState, ref step.GitRef) {
	restub(&s.Mock, "GitRef").Return(ref, true).Maybe()
}

// worktreeFixture is a Worktree with its host and repository state.
type worktreeFixture struct {
	worktree *Worktree
	host     *MockBasedWorktreeHost
	state    *servicemock.MockBasedRepositoryState
}

// newWorktree returns the Worktree of a scenario that named its project, on a host
// mock that expects only what each test sets.
func newWorktree(t *testing.T) worktreeFixture {
	h := &MockBasedWorktreeHost{}
	h.Test(t)
	t.Cleanup(func() { h.AssertExpectations(t) })
	h.On("Require").Return(nil).Maybe()
	s := newRepositoryState(t)
	return worktreeFixture{worktree: NewWorktree("acme", h, s), host: h, state: s}
}

// newStaterWorktree is newWorktree on a host that is a WorktreeStater.
func newStaterWorktree(t *testing.T) (*Worktree, *MockBasedWorktreeStater) {
	h := &MockBasedWorktreeStater{}
	h.Test(t)
	t.Cleanup(func() { h.AssertExpectations(t) })
	h.On("Require").Return(nil).Maybe()
	return NewWorktree("acme", h, newRepositoryState(t)), h
}

// recorded returns the last Git ref s was given, and whether it was given one.
func recorded(s *servicemock.MockBasedRepositoryState) (step.GitRef, bool) {
	var ref step.GitRef
	found := false
	for _, c := range s.Calls {
		if c.Method == "WithGitRef" {
			ref, found = c.Arguments.Get(0).(step.GitRef), true //nolint:forcetypeassert // WithGitRef's argument
		}
	}
	return ref, found
}

// onBranch makes w work on the existing branch name.
func onBranch(w *Worktree, name string) {
	w.branch = &branch{name: name}
}

// onNewBranch makes w work on the new branch name, based on base.
func onNewBranch(w *Worktree, name, base string) {
	w.branch = &branch{name: name, base: base}
}

// onMergeRequest makes w work on the open merge request id, from source.
func onMergeRequest(w *Worktree, id int64, source string) {
	w.mergeRequest = &MergeRequest{ID: id, SourceBranch: source, Open: true}
}

// runsFixture is a Runs with its finder and engine state.
type runsFixture struct {
	runs   *Runs[int64, step.GitRef]
	finder *MockBasedRunFinder
	state  *servicemock.MockBasedEngineState
}

// newRuns returns the Runs of a scenario whose finder can find runs, and
// searches for a Git event's run by the ref itself.
func newRuns(t *testing.T) runsFixture {
	f := &MockBasedRunFinder{}
	f.Test(t)
	t.Cleanup(func() { f.AssertExpectations(t) })
	f.On("Require").Return(nil).Maybe()
	f.On("Search", mock.Anything).Return(func(ref step.GitRef) step.GitRef { return ref }).Maybe()
	f.On("Record", mock.Anything).Return().Maybe()
	s := newEngineState(t)
	return runsFixture{runs: NewRunsWithFinder[int64, step.GitRef]("acme", f, s), finder: f, state: s}
}

// recordedFixture is a Runs with its recorder and engine state.
type recordedFixture struct {
	runs     *Runs[string, NoSearch]
	recorder *MockBasedRunRecorder
	state    *servicemock.MockBasedEngineState
}

// newRecorded returns the Runs of an engine that Git events never start.
func newRecorded(t *testing.T) recordedFixture {
	rec := &MockBasedRunRecorder{}
	rec.Test(t)
	t.Cleanup(func() { rec.AssertExpectations(t) })
	rec.On("Require").Return(nil).Maybe()
	rec.On("Record", mock.Anything).Return().Maybe()
	s := newEngineState(t)
	return recordedFixture{runs: NewRuns[string]("acme", rec, s), recorder: rec, state: s}
}
