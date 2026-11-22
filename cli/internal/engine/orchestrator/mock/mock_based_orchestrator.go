package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/engine/orchestrator"
)

// MockBasedOrchestrator is the testify mock of orchestrator.Orchestrator.
type MockBasedOrchestrator struct {
	mock.Mock
}

// Run returns what the expectation set with On("Run", ...).Return(result, err).
func (m *MockBasedOrchestrator) Run(ctx context.Context, plan orchestrator.Plan) (*orchestrator.Result, error) {
	args := m.Called(ctx, plan)
	result, _ := args.Get(0).(*orchestrator.Result)
	return result, args.Error(1)
}
