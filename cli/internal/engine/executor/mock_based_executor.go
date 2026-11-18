package executor

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedExecutor is the testify mock of Executor.
type MockBasedExecutor struct {
	mock.Mock
}

// Execute returns what the expectation set with On("Execute", ...).Return(report, err).
func (m *MockBasedExecutor) Execute(ctx context.Context, execution Execution) (*Report, error) {
	args := m.Called(ctx, execution)
	report, _ := args.Get(0).(*Report)
	return report, args.Error(1)
}
