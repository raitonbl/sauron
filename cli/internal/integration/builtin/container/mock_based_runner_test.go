package container

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedRunner is the testify mock of runner.
type MockBasedRunner struct {
	mock.Mock
}

func (m *MockBasedRunner) Run(ctx context.Context, cmd service.Command) (service.RunResult, error) {
	args := m.Called(ctx, cmd)
	r, _ := args.Get(0).(service.RunResult)
	return r, args.Error(1)
}
