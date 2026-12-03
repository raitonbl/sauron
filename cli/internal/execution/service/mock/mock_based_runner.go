package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// An expectation returns the run's error, or a func that runs the plan and returns it.
type MockBasedRunner struct {
	mock.Mock
}

func (m *MockBasedRunner) Run(ctx context.Context, plan service.RunPlan) error {
	args := m.Called(ctx, plan)
	if run, ok := args.Get(0).(func(context.Context, service.RunPlan) error); ok {
		return run(ctx, plan)
	}
	return args.Error(0)
}
