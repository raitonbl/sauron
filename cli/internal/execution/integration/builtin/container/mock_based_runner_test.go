package container

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type MockBasedRunner struct {
	mock.Mock
}

func (m *MockBasedRunner) Run(ctx context.Context, cmd service.Command) (service.CommandResult, error) {
	args := m.Called(ctx, cmd)
	r, _ := args.Get(0).(service.CommandResult)
	return r, args.Error(1)
}
