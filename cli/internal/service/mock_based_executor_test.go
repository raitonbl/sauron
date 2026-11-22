package service

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedExecutor is the testify mock of executor.
type MockBasedExecutor struct {
	mock.Mock
}

// Execute returns what the expectation set with On("Execute", ...).Return(report, err).
func (m *MockBasedExecutor) Execute(ctx context.Context, b batch) (*report, error) {
	args := m.Called(ctx, b)
	report, _ := args.Get(0).(*report)
	return report, args.Error(1)
}
