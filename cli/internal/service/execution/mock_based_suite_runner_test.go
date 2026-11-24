package execution

import (
	"context"

	"github.com/stretchr/testify/mock"
)

type MockBasedSuiteRunner struct {
	mock.Mock
}

// Run returns what the expectation set with On("Run", ...).Return(report, err); a report
// given as a func(suite) *report is called with the suite run.
func (m *MockBasedSuiteRunner) Run(ctx context.Context, s suite) (*report, error) {
	args := m.Called(ctx, s)
	if of, ok := args.Get(0).(func(suite) *report); ok {
		return of(s), args.Error(1)
	}
	report, _ := args.Get(0).(*report)
	return report, args.Error(1)
}
