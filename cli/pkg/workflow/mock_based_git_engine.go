package workflow

import (
	"context"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/mock"
)

// MockBasedGitEngine is the testify mock of GitEngine.
type MockBasedGitEngine struct {
	mock.Mock
}

func (m *MockBasedGitEngine) UsingWorkflow(ctx context.Context, workflow string) (context.Context, error) {
	args := m.Called(ctx, workflow)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedGitEngine) WorkflowIsStartedOnBranch(ctx context.Context) (context.Context, error) {
	args := m.Called(ctx)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedGitEngine) WorkflowIsStartedOnBranchWithVariables(ctx context.Context, variables *godog.Table) (context.Context, error) {
	args := m.Called(ctx, variables)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedGitEngine) WorkflowIsStartedOnCommit(ctx context.Context) (context.Context, error) {
	args := m.Called(ctx)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedGitEngine) WorkflowIsStartedOnCommitWithVariables(ctx context.Context, variables *godog.Table) (context.Context, error) {
	args := m.Called(ctx, variables)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedGitEngine) UserTriggersJob(ctx context.Context, job string) (context.Context, error) {
	args := m.Called(ctx, job)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedGitEngine) UserTriggersJobWithVariables(ctx context.Context, job string, variables *godog.Table) (context.Context, error) {
	args := m.Called(ctx, job, variables)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedGitEngine) WorkflowStatusShouldBe(ctx context.Context, status string) error {
	return m.Called(ctx, status).Error(0)
}

func (m *MockBasedGitEngine) WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error {
	return m.Called(ctx, limit).Error(0)
}

func (m *MockBasedGitEngine) WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error {
	return m.Called(ctx, limit).Error(0)
}

func (m *MockBasedGitEngine) WorkflowShouldHaveAnArtifact(ctx context.Context, artifact string) error {
	return m.Called(ctx, artifact).Error(0)
}

func (m *MockBasedGitEngine) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts *godog.Table) error {
	return m.Called(ctx, artifacts).Error(0)
}

func (m *MockBasedGitEngine) JobsShouldBe(ctx context.Context, jobs *godog.Table) error {
	return m.Called(ctx, jobs).Error(0)
}

func (m *MockBasedGitEngine) JobsShouldBeExactly(ctx context.Context, jobs *godog.Table) error {
	return m.Called(ctx, jobs).Error(0)
}

func (m *MockBasedGitEngine) JobShouldExist(ctx context.Context, job string) error {
	return m.Called(ctx, job).Error(0)
}

func (m *MockBasedGitEngine) JobStatusShouldBe(ctx context.Context, job string, status string) error {
	return m.Called(ctx, job, status).Error(0)
}

func (m *MockBasedGitEngine) JobShouldTakeAtMost(ctx context.Context, job string, limit time.Duration) error {
	return m.Called(ctx, job, limit).Error(0)
}

func (m *MockBasedGitEngine) JobShouldTakeAtLeast(ctx context.Context, job string, limit time.Duration) error {
	return m.Called(ctx, job, limit).Error(0)
}

func (m *MockBasedGitEngine) JobLogShouldContain(ctx context.Context, job string, text string) error {
	return m.Called(ctx, job, text).Error(0)
}

func (m *MockBasedGitEngine) JobLogShouldMatch(ctx context.Context, job string, regex string) error {
	return m.Called(ctx, job, regex).Error(0)
}

func (m *MockBasedGitEngine) JobShouldHaveAnArtifact(ctx context.Context, job string, artifact string) error {
	return m.Called(ctx, job, artifact).Error(0)
}

func (m *MockBasedGitEngine) JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts *godog.Table) error {
	return m.Called(ctx, job, artifacts).Error(0)
}

func (m *MockBasedGitEngine) Not() NegatedEngine {
	not, _ := m.Called().Get(0).(NegatedEngine)
	return not
}

func (m *MockBasedGitEngine) WorkflowIsStartedOnMergeRequest(ctx context.Context) (context.Context, error) {
	args := m.Called(ctx)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedGitEngine) WorkflowShouldBeTriggered(ctx context.Context) error {
	return m.Called(ctx).Error(0)
}

func (m *MockBasedGitEngine) NotGit() NegatedGitEngine {
	not, _ := m.Called().Get(0).(NegatedGitEngine)
	return not
}
