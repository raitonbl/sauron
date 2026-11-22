package worktree

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedHost is a testify mock of Host.
type MockBasedHost struct {
	mock.Mock
}

func (m *MockBasedHost) Require() error {
	return m.Called().Error(0)
}

func (m *MockBasedHost) BranchExists(ctx context.Context, name string) (bool, error) {
	args := m.Called(ctx, name)
	return args.Bool(0), args.Error(1)
}

func (m *MockBasedHost) MergeRequest(ctx context.Context, id int64) (MergeRequest, error) {
	args := m.Called(ctx, id)
	mr, _ := args.Get(0).(MergeRequest)
	return mr, args.Error(1)
}

func (m *MockBasedHost) OpenMergeRequest(ctx context.Context, source, target string) (MergeRequest, error) {
	args := m.Called(ctx, source, target)
	mr, _ := args.Get(0).(MergeRequest)
	return mr, args.Error(1)
}

func (m *MockBasedHost) Read(ctx context.Context, path, ref string) (File, error) {
	args := m.Called(ctx, path, ref)
	f, _ := args.Get(0).(File)
	return f, args.Error(1)
}

func (m *MockBasedHost) Commit(ctx context.Context, branch, start string, changes []Change) (Commit, error) {
	args := m.Called(ctx, branch, start, changes)
	c, _ := args.Get(0).(Commit)
	return c, args.Error(1)
}

// MockBasedStater is a testify mock of a Host that is a Stater.
type MockBasedStater struct {
	MockBasedHost
}

func (m *MockBasedStater) Stat(ctx context.Context, path, ref string) (File, error) {
	args := m.Called(ctx, path, ref)
	f, _ := args.Get(0).(File)
	return f, args.Error(1)
}
