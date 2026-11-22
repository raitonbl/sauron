package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// MockBasedExecutionService is the testify mock of service.ExecutionService.
type MockBasedExecutionService struct {
	mock.Mock
}

// Run returns what the expectation set with On("Run", ...).Return(result, err).
func (m *MockBasedExecutionService) Run(ctx context.Context, plan service.ExecutionPlan) (*service.ExecutionResult, error) {
	args := m.Called(ctx, plan)
	result, _ := args.Get(0).(*service.ExecutionResult)
	return result, args.Error(1)
}
