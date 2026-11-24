package service

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockBasedExecutor struct {
	mock.Mock
}

// Execute returns what the expectation set with On("Execute", ...).Return(report, err);
// a report given as a func(suite) *report is called with the suite run.
func (m *MockBasedExecutor) Execute(ctx context.Context, s suite) (*report, error) {
	args := m.Called(ctx, s)
	if of, ok := args.Get(0).(func(suite) *report); ok {
		return of(s), args.Error(1)
	}
	report, _ := args.Get(0).(*report)
	return report, args.Error(1)
}
