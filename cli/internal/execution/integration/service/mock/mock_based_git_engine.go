package mock

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type MockBasedGitEngine struct {
	MockBasedEngine
}

func (m *MockBasedGitEngine) ProjectHasVariables(ctx context.Context, variables []service.Variable) (context.Context, error) {
	args := m.Called(ctx, variables)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedGitEngine) WorkflowShouldBeTriggered(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func (m *MockBasedGitEngine) NoWorkflowShouldBeTriggered(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}
