package orchestrator

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedOrchestrator is the testify mock of Orchestrator.
type MockBasedOrchestrator struct {
	mock.Mock
}

// Run returns what the expectation set with On("Run", ...).Return(result, err).
func (m *MockBasedOrchestrator) Run(ctx context.Context, plan Plan) (*Result, error) {
	args := m.Called(ctx, plan)
	result, _ := args.Get(0).(*Result)
	return result, args.Error(1)
}
