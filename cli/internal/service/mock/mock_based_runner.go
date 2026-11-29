package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type MockBasedRunner struct {
	mock.Mock
}

func (m *MockBasedRunner) Run(ctx context.Context, plan service.ExecutionPlan) (*service.ExecutionResult, error) {
	args := m.Called(ctx, plan)
	result, _ := args.Get(0).(*service.ExecutionResult)
	return result, args.Error(1)
}
