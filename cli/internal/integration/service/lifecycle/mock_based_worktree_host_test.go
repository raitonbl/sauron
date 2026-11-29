package lifecycle

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedWorktreeHost is a testify mock of WorktreeHost.
type MockBasedWorktreeHost struct {
	mock.Mock
}

func (m *MockBasedWorktreeHost) Require() error {
	return m.Called().Error(0)
}

func (m *MockBasedWorktreeHost) BranchExists(ctx context.Context, name string) (bool, error) {
	args := m.Called(ctx, name)
	return args.Bool(0), args.Error(1)
}

func (m *MockBasedWorktreeHost) MergeRequest(ctx context.Context, id int64) (MergeRequest, error) {
	args := m.Called(ctx, id)
	mr, _ := args.Get(0).(MergeRequest)
	return mr, args.Error(1)
}

func (m *MockBasedWorktreeHost) OpenMergeRequest(ctx context.Context, source, target string) (MergeRequest, error) {
	args := m.Called(ctx, source, target)
	mr, _ := args.Get(0).(MergeRequest)
	return mr, args.Error(1)
}

func (m *MockBasedWorktreeHost) Read(ctx context.Context, path, ref string) (File, error) {
	args := m.Called(ctx, path, ref)
	f, _ := args.Get(0).(File)
	return f, args.Error(1)
}

func (m *MockBasedWorktreeHost) Commit(ctx context.Context, branch, start string, changes []Change) (Commit, error) {
	args := m.Called(ctx, branch, start, changes)
	c, _ := args.Get(0).(Commit)
	return c, args.Error(1)
}

// MockBasedWorktreeStater is a testify mock of a WorktreeHost that is a worktreeStater.
type MockBasedWorktreeStater struct {
	MockBasedWorktreeHost
}

func (m *MockBasedWorktreeStater) Stat(ctx context.Context, path, ref string) (File, error) {
	args := m.Called(ctx, path, ref)
	f, _ := args.Get(0).(File)
	return f, args.Error(1)
}
