package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

type MockBasedExecutionService struct {
	mock.Mock
}

func (m *MockBasedExecutionService) Schedule(ctx context.Context, spec service.ExecutionSpec) (model.ExecutionSnapshot, error) {
	args := m.Called(ctx, spec)
	snapshot, _ := args.Get(0).(model.ExecutionSnapshot)
	return snapshot, args.Error(1)
}

func (m *MockBasedExecutionService) Conflicts(project, name string) ([]error, error) {
	args := m.Called(project, name)
	conflicts, _ := args.Get(0).([]error)
	return conflicts, args.Error(1)
}

func (m *MockBasedExecutionService) Cancel(id string) (model.ExecutionSnapshot, error) {
	args := m.Called(id)
	snapshot, _ := args.Get(0).(model.ExecutionSnapshot)
	return snapshot, args.Error(1)
}

func (m *MockBasedExecutionService) Drain(id string) error {
	return m.Called(id).Error(0)
}

func (m *MockBasedExecutionService) Remove(id string) error {
	return m.Called(id).Error(0)
}

func (m *MockBasedExecutionService) Get(id string) (model.ExecutionSnapshot, error) {
	args := m.Called(id)
	snapshot, _ := args.Get(0).(model.ExecutionSnapshot)
	return snapshot, args.Error(1)
}

func (m *MockBasedExecutionService) List() ([]model.ExecutionSnapshot, string) {
	args := m.Called()
	all, _ := args.Get(0).([]model.ExecutionSnapshot)
	return all, args.String(1)
}

// Never calls read: a test does, in its Run.
func (m *MockBasedExecutionService) View(id string, read func(model.ExecutionSnapshot, *model.RunState)) error {
	return m.Called(id, read).Error(0)
}

func (m *MockBasedExecutionService) Wait(ctx context.Context, id string) (model.ExecutionSnapshot, error) {
	args := m.Called(ctx, id)
	snapshot, _ := args.Get(0).(model.ExecutionSnapshot)
	return snapshot, args.Error(1)
}

func (m *MockBasedExecutionService) Stop(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func (m *MockBasedExecutionService) Subscribe(from string, accept func(model.APIEvent) bool) *event.Subscription[model.APIEvent] {
	args := m.Called(from, accept)
	subscription, _ := args.Get(0).(*event.Subscription[model.APIEvent])
	return subscription
}

// Never calls then: a test does, in its Run.
func (m *MockBasedExecutionService) RemoveProject(project string, then func() error) error {
	return m.Called(project, then).Error(0)
}
