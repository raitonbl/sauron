package workflow

import (
	"context"
	"time"

	"github.com/cucumber/godog"
	"github.com/delfimarime/hecate/cli/pkg/plugin"
	"github.com/stretchr/testify/mock"
)

// MockBasedEngine is the testify mock of Engine.
type MockBasedEngine struct {
	mock.Mock
}

func (m *MockBasedEngine) UsingWorkflow(ctx context.Context, workflow string) (context.Context, error) {
	args := m.Called(ctx, workflow)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) WorkflowIsStartedOnBranch(ctx context.Context) (context.Context, error) {
	args := m.Called(ctx)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) WorkflowIsStartedOnBranchWithVariables(ctx context.Context, variables *godog.Table) (context.Context, error) {
	args := m.Called(ctx, variables)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) WorkflowIsStartedOnCommit(ctx context.Context) (context.Context, error) {
	args := m.Called(ctx)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) WorkflowIsStartedOnCommitWithVariables(ctx context.Context, variables *godog.Table) (context.Context, error) {
	args := m.Called(ctx, variables)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) UserTriggersJob(ctx context.Context, job string) (context.Context, error) {
	args := m.Called(ctx, job)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) UserTriggersJobWithVariables(ctx context.Context, job string, variables *godog.Table) (context.Context, error) {
	args := m.Called(ctx, job, variables)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) WorkflowStatusShouldBe(ctx context.Context, status string) error {
	return m.Called(ctx, status).Error(0)
}

func (m *MockBasedEngine) WorkflowShouldTakeAtMost(ctx context.Context, limit time.Duration) error {
	return m.Called(ctx, limit).Error(0)
}

func (m *MockBasedEngine) WorkflowShouldTakeAtLeast(ctx context.Context, limit time.Duration) error {
	return m.Called(ctx, limit).Error(0)
}

func (m *MockBasedEngine) WorkflowShouldHaveAnArtifact(ctx context.Context, artifact string) error {
	return m.Called(ctx, artifact).Error(0)
}

func (m *MockBasedEngine) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts *godog.Table) error {
	return m.Called(ctx, artifacts).Error(0)
}

func (m *MockBasedEngine) JobsShouldBe(ctx context.Context, jobs *godog.Table) error {
	return m.Called(ctx, jobs).Error(0)
}

func (m *MockBasedEngine) JobsShouldBeExactly(ctx context.Context, jobs *godog.Table) error {
	return m.Called(ctx, jobs).Error(0)
}

func (m *MockBasedEngine) JobShouldExist(ctx context.Context, job string) error {
	return m.Called(ctx, job).Error(0)
}

func (m *MockBasedEngine) JobStatusShouldBe(ctx context.Context, job string, status string) error {
	return m.Called(ctx, job, status).Error(0)
}

func (m *MockBasedEngine) JobShouldTakeAtMost(ctx context.Context, job string, limit time.Duration) error {
	return m.Called(ctx, job, limit).Error(0)
}

func (m *MockBasedEngine) JobShouldTakeAtLeast(ctx context.Context, job string, limit time.Duration) error {
	return m.Called(ctx, job, limit).Error(0)
}

func (m *MockBasedEngine) JobLogShouldContain(ctx context.Context, job string, text string) error {
	return m.Called(ctx, job, text).Error(0)
}

func (m *MockBasedEngine) JobLogShouldMatch(ctx context.Context, job string, regex string) error {
	return m.Called(ctx, job, regex).Error(0)
}

func (m *MockBasedEngine) JobShouldHaveAnArtifact(ctx context.Context, job string, artifact string) error {
	return m.Called(ctx, job, artifact).Error(0)
}

func (m *MockBasedEngine) JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts *godog.Table) error {
	return m.Called(ctx, job, artifacts).Error(0)
}

func (m *MockBasedEngine) Not() NegatedEngine {
	not, _ := m.Called().Get(0).(NegatedEngine)
	return not
}

// nextContext is the ctx a mocked action returns: the one set with Return, else the
// one it was given.
func nextContext(args mock.Arguments, ctx context.Context) context.Context {
	if next, ok := args.Get(0).(context.Context); ok {
		return next
	}
	return ctx
}

// MockBasedEngineFactory is the testify mock of EngineFactory.
type MockBasedEngineFactory struct {
	mock.Mock
}

func (m *MockBasedEngineFactory) New(state plugin.EngineState) (Engine, error) {
	args := m.Called(state)
	e, _ := args.Get(0).(Engine)
	return e, args.Error(1)
}
