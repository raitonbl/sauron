package mock

import "context"

type MockBasedGitEngine struct {
	MockBasedEngine
}

func (m *MockBasedGitEngine) WorkflowShouldBeTriggered(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func (m *MockBasedGitEngine) NoWorkflowShouldBeTriggered(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}
