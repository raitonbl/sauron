package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/engine/executor"
)

// MockBasedExecutor is the testify mock of executor.Executor.
type MockBasedExecutor struct {
	mock.Mock
}

// Execute returns what the expectation set with On("Execute", ...).Return(report, err).
func (m *MockBasedExecutor) Execute(ctx context.Context, execution executor.Execution) (*executor.Report, error) {
	args := m.Called(ctx, execution)
	report, _ := args.Get(0).(*executor.Report)
	return report, args.Error(1)
}
