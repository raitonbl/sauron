package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

type MockBasedClient struct {
	mock.Mock
}

func (m *MockBasedClient) Clone(ctx context.Context, uri, dir string, opts ...git.CloneOption) error {
	return m.Called(ctx, uri, dir, opts).Error(0)
}

func (m *MockBasedClient) Fetch(ctx context.Context, dir, ref string) (string, error) {
	args := m.Called(ctx, dir, ref)
	return args.String(0), args.Error(1)
}

func (m *MockBasedClient) FetchBlobs(ctx context.Context, dir, commit string, paths []string) error {
	return m.Called(ctx, dir, commit, paths).Error(0)
}

func (m *MockBasedClient) Reset(ctx context.Context, dir, commit string) error {
	return m.Called(ctx, dir, commit).Error(0)
}

func (m *MockBasedClient) Head(ctx context.Context, dir string) (string, error) {
	args := m.Called(ctx, dir)
	return args.String(0), args.Error(1)
}

func (m *MockBasedClient) AddWorktree(ctx context.Context, dir, path, commit string) error {
	return m.Called(ctx, dir, path, commit).Error(0)
}

func (m *MockBasedClient) RemoveWorktree(ctx context.Context, dir, path string) error {
	return m.Called(ctx, dir, path).Error(0)
}

func (m *MockBasedClient) ListFiles(ctx context.Context, dir, commit string) ([]string, error) {
	args := m.Called(ctx, dir, commit)
	files, _ := args.Get(0).([]string)
	return files, args.Error(1)
}

func (m *MockBasedClient) Changed(ctx context.Context, dir string) ([]string, error) {
	args := m.Called(ctx, dir)
	paths, _ := args.Get(0).([]string)
	return paths, args.Error(1)
}

func (m *MockBasedClient) Show(ctx context.Context, dir, commit, path string) ([]byte, error) {
	args := m.Called(ctx, dir, commit, path)
	data, _ := args.Get(0).([]byte)
	return data, args.Error(1)
}
