package builtin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedContainers is the testify mock of containers.
type MockBasedContainers struct {
	mock.Mock
}

func (m *MockBasedContainers) Run(ctx context.Context, alias, image string, args []string) (service.RunResult, error) {
	called := m.Called(ctx, alias, image, args)
	r, _ := called.Get(0).(service.RunResult)
	return r, called.Error(1)
}

func (m *MockBasedContainers) Start(ctx context.Context, alias, image string) error {
	return m.Called(ctx, alias, image).Error(0)
}

func (m *MockBasedContainers) Exec(ctx context.Context, alias string, args []string) (service.RunResult, error) {
	called := m.Called(ctx, alias, args)
	r, _ := called.Get(0).(service.RunResult)
	return r, called.Error(1)
}
