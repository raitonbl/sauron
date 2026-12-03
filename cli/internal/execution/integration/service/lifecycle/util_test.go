package lifecycle

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	servicemock "github.com/raitonbl/sauron/cli/internal/execution/integration/service/mock"
)

const testRun int64 = 901

var (
	errBoom       = errors.New("boom")
	errNoProject  = errors.New("acme: no project")
	hostTime      = time.Date(2026, 11, 21, 10, 0, 0, 0, time.UTC)
	madeCommit    = Commit{SHA: "4f2a9c1", URL: "https://git.local/group/x/-/commit/4f2a9c1", At: hostTime}
	stagedChanges = []Change{{Path: "VERSION", Content: "1.0.0"}}
	pushedRef     = step.GitRef{Branch: "develop", SHA: "4f2a9c1", Event: step.EventPush}
)

func mustGlob(t *testing.T, s string) step.Glob {
	t.Helper()
	g, err := step.ParseGlob(s)
	require.NoError(t, err)
	return g
}

func newRepositoryState(t *testing.T) *servicemock.MockBasedRepositoryState {
	s := &servicemock.MockBasedRepositoryState{}
	s.Test(t)
	t.Cleanup(func() { s.AssertExpectations(t) })
	s.On("SetGitRef", mock.Anything).Return(nil).Maybe()
	s.On("CommitMessage").Return("test(sauron): a commit").Maybe()
	s.On("SetCommit", mock.Anything, mock.Anything).Return(nil).Maybe()
	return s
}

func newEngineState(t *testing.T) *servicemock.MockBasedEngineState {
	s := &servicemock.MockBasedEngineState{}
	s.Test(t)
	t.Cleanup(func() { s.AssertExpectations(t) })
	s.On("GitRef").Return(step.GitRef{}, false).Maybe()
	s.On("SetWorkflow", mock.Anything).Return(nil).Maybe()
	return s
}

// Replaces the stubs of method with a new one, to set up what the fixture stubbed.
func restub(m *mock.Mock, method string, args ...any) *mock.Call {
	m.ExpectedCalls = slices.DeleteFunc(m.ExpectedCalls, func(c *mock.Call) bool { return c.Method == method })
	return m.On(method, args...)
}

func recordGitRef(s *servicemock.MockBasedEngineState, ref step.GitRef) {
	restub(&s.Mock, "GitRef").Return(ref, true).Maybe()
}

type worktreeFixture struct {
	worktree *Worktree
	host     *MockBasedWorktreeHost
	state    *servicemock.MockBasedRepositoryState
}

func newWorktree(t *testing.T) worktreeFixture {
	h := &MockBasedWorktreeHost{}
	h.Test(t)
	t.Cleanup(func() { h.AssertExpectations(t) })
	h.On("RequireProject").Return(nil).Maybe()
	s := newRepositoryState(t)
	return worktreeFixture{worktree: NewWorktree("acme", h, s), host: h, state: s}
}

func newStaterWorktree(t *testing.T) (*Worktree, *MockBasedWorktreeStater) {
	h := &MockBasedWorktreeStater{}
	h.Test(t)
	t.Cleanup(func() { h.AssertExpectations(t) })
	h.On("RequireProject").Return(nil).Maybe()
	return NewWorktree("acme", h, newRepositoryState(t)), h
}

func lastRecordedGitRef(s *servicemock.MockBasedRepositoryState) (step.GitRef, bool) {
	var ref step.GitRef
	found := false
	for _, c := range s.Calls {
		if c.Method == "SetGitRef" {
			ref, found = c.Arguments.Get(0).(step.GitRef), true //nolint:forcetypeassert // SetGitRef's argument
		}
	}
	return ref, found
}

func onBranch(w *Worktree, name string) {
	w.branch = &branch{name: name}
}

func onNewBranch(w *Worktree, name, base string) {
	w.branch = &branch{name: name, base: base}
}

func onMergeRequest(w *Worktree, id int64, source string) {
	w.mergeRequest = &MergeRequest{ID: id, SourceBranch: source, Open: true}
}

type runTrackerFixture struct {
	runs   *RunTracker[int64, step.GitRef]
	finder *MockBasedRunFinder
	state  *servicemock.MockBasedEngineState
}

func newRunTracker(t *testing.T) runTrackerFixture {
	f := &MockBasedRunFinder{}
	f.Test(t)
	t.Cleanup(func() { f.AssertExpectations(t) })
	f.On("Require").Return(nil).Maybe()
	f.On("QueryFor", mock.Anything).Return(func(ref step.GitRef) step.GitRef { return ref }).Maybe()
	f.On("Record", mock.Anything).Return().Maybe()
	s := newEngineState(t)
	return runTrackerFixture{runs: NewRunTrackerWithFinder[int64, step.GitRef]("acme", f, s), finder: f, state: s}
}

type finderlessRunTrackerFixture struct {
	runs     *RunTracker[string, NoQuery]
	recorder *MockBasedRunRecorder
	state    *servicemock.MockBasedEngineState
}

func newRunTrackerWithoutFinder(t *testing.T) finderlessRunTrackerFixture {
	rec := &MockBasedRunRecorder{}
	rec.Test(t)
	t.Cleanup(func() { rec.AssertExpectations(t) })
	rec.On("Require").Return(nil).Maybe()
	rec.On("Record", mock.Anything).Return().Maybe()
	s := newEngineState(t)
	return finderlessRunTrackerFixture{runs: NewRunTracker[string]("acme", rec, s), recorder: rec, state: s}
}
