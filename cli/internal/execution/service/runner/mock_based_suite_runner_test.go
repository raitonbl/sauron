package runner

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockBasedSuiteRunner struct {
	mock.Mock
}

func (m *MockBasedSuiteRunner) Run(ctx context.Context, s suite) error {
	return m.Called(ctx, s).Error(0)
}
