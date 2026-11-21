package workflow

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedNegatedGitEngine is the testify mock of NegatedGitEngine.
type MockBasedNegatedGitEngine struct {
	mock.Mock
}

func (m *MockBasedNegatedGitEngine) JobShouldExist(ctx context.Context, job string) error {
	return m.Called(ctx, job).Error(0)
}

func (m *MockBasedNegatedGitEngine) JobLogShouldContain(ctx context.Context, job string, text string) error {
	return m.Called(ctx, job, text).Error(0)
}

func (m *MockBasedNegatedGitEngine) JobLogShouldMatch(ctx context.Context, job string, regex string) error {
	return m.Called(ctx, job, regex).Error(0)
}

func (m *MockBasedNegatedGitEngine) WorkflowShouldBeTriggered(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}
