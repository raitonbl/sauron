package mock

import "context"

// MockBasedGitEngine is the testify mock of workflow.GitEngine.
type MockBasedGitEngine struct {
	MockBasedEngine
}

func (m *MockBasedGitEngine) WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error) {
	args := m.Called(ctx)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedGitEngine) WorkflowShouldBeTriggered(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func (m *MockBasedGitEngine) NoWorkflowShouldBeTriggered(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}
