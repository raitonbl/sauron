package execution

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedSuiteRunner returns the error set with On("Run", ...).Return(err); a test tells
// the suite's monitor of its scenarios with .Run(func(mock.Arguments)).
type MockBasedSuiteRunner struct {
	mock.Mock
}

func (m *MockBasedSuiteRunner) Run(ctx context.Context, s suite) error {
	return m.Called(ctx, s).Error(0)
}
