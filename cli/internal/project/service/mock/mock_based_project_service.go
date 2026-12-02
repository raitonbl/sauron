package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/project/model"
	"github.com/raitonbl/sauron/cli/internal/project/service"
)

type MockBasedProjectService struct {
	mock.Mock
}

func (m *MockBasedProjectService) List(ctx context.Context) ([]model.Summary, error) {
	args := m.Called(ctx)
	all, _ := args.Get(0).([]model.Summary)
	return all, args.Error(1)
}

func (m *MockBasedProjectService) Get(ctx context.Context, name string) (model.Summary, error) {
	args := m.Called(ctx, name)
	summary, _ := args.Get(0).(model.Summary)
	return summary, args.Error(1)
}

func (m *MockBasedProjectService) Add(ctx context.Context, req service.AddRequest) (model.Summary, error) {
	args := m.Called(ctx, req)
	summary, _ := args.Get(0).(model.Summary)
	return summary, args.Error(1)
}

func (m *MockBasedProjectService) UpdateRef(ctx context.Context, name, ref string) (model.Summary, error) {
	args := m.Called(ctx, name, ref)
	summary, _ := args.Get(0).(model.Summary)
	return summary, args.Error(1)
}

func (m *MockBasedProjectService) Fetch(ctx context.Context, name string) (string, error) {
	args := m.Called(ctx, name)
	return args.String(0), args.Error(1)
}

func (m *MockBasedProjectService) Remove(ctx context.Context, name string) error {
	return m.Called(ctx, name).Error(0)
}

func (m *MockBasedProjectService) ReadFile(ctx context.Context, name, commit, file string) ([]byte, error) {
	args := m.Called(ctx, name, commit, file)
	data, _ := args.Get(0).([]byte)
	return data, args.Error(1)
}

func (m *MockBasedProjectService) Browse(ctx context.Context, uri, ref string) (model.Tree, error) {
	args := m.Called(ctx, uri, ref)
	tree, _ := args.Get(0).(model.Tree)
	return tree, args.Error(1)
}
