package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

type MockBasedExecutionService struct {
	mock.Mock
}

func (m *MockBasedExecutionService) Schedule(ctx context.Context, spec service.ExecutionSpec) (service.ExecutionSnapshot, error) {
	args := m.Called(ctx, spec)
	snapshot, _ := args.Get(0).(service.ExecutionSnapshot)
	return snapshot, args.Error(1)
}

func (m *MockBasedExecutionService) Conflicts(name, reportDirectory string) ([]error, error) {
	args := m.Called(name, reportDirectory)
	conflicts, _ := args.Get(0).([]error)
	return conflicts, args.Error(1)
}

func (m *MockBasedExecutionService) Cancel(id string) (service.ExecutionSnapshot, error) {
	args := m.Called(id)
	snapshot, _ := args.Get(0).(service.ExecutionSnapshot)
	return snapshot, args.Error(1)
}

func (m *MockBasedExecutionService) Drain(id string) error {
	return m.Called(id).Error(0)
}

func (m *MockBasedExecutionService) Remove(id string) error {
	return m.Called(id).Error(0)
}

func (m *MockBasedExecutionService) Get(id string) (service.ExecutionSnapshot, error) {
	args := m.Called(id)
	snapshot, _ := args.Get(0).(service.ExecutionSnapshot)
	return snapshot, args.Error(1)
}

func (m *MockBasedExecutionService) List() ([]service.ExecutionSnapshot, string) {
	args := m.Called()
	all, _ := args.Get(0).([]service.ExecutionSnapshot)
	return all, args.String(1)
}

// View never calls read: a test does, in its Run.
func (m *MockBasedExecutionService) View(id string, read func(service.ExecutionSnapshot, *service.RunState)) error {
	return m.Called(id, read).Error(0)
}

func (m *MockBasedExecutionService) Wait(ctx context.Context, id string) (service.ExecutionSnapshot, error) {
	args := m.Called(ctx, id)
	snapshot, _ := args.Get(0).(service.ExecutionSnapshot)
	return snapshot, args.Error(1)
}

func (m *MockBasedExecutionService) Stop(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func (m *MockBasedExecutionService) Subscribe(from string, accept func(service.APIEvent) bool) *event.Subscription[service.APIEvent] {
	args := m.Called(from, accept)
	subscription, _ := args.Get(0).(*event.Subscription[service.APIEvent])
	return subscription
}
