package builtin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type MockBasedContainers struct {
	mock.Mock
}

func (m *MockBasedContainers) Run(ctx context.Context, image string, args []string) (service.CommandResult, error) {
	called := m.Called(ctx, image, args)
	r, _ := called.Get(0).(service.CommandResult)
	return r, called.Error(1)
}

func (m *MockBasedContainers) Start(ctx context.Context, alias, image string) error {
	return m.Called(ctx, alias, image).Error(0)
}

func (m *MockBasedContainers) Exec(ctx context.Context, alias string, args []string) (service.CommandResult, error) {
	called := m.Called(ctx, alias, args)
	r, _ := called.Get(0).(service.CommandResult)
	return r, called.Error(1)
}
