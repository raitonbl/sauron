package mock

import (
	"context"
	"regexp"
	"time"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/cli/internal/integration/provider"
	"github.com/delfimarime/hecate/plugin-sdk/step"
)

// MockBasedEngine is the testify mock of provider.Engine.
type MockBasedEngine struct {
	mock.Mock
}

func (m *MockBasedEngine) UsingWorkflow(ctx context.Context, workflow step.Glob) (context.Context, error) {
	args := m.Called(ctx, workflow)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) WorkflowIsStartedOnBranch(ctx context.Context, variables []provider.Variable) (context.Context, error) {
	args := m.Called(ctx, variables)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) WorkflowIsStartedOnCommit(ctx context.Context, variables []provider.Variable) (context.Context, error) {
	args := m.Called(ctx, variables)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) UserTriggersJob(ctx context.Context, job string, variables []provider.Variable) (context.Context, error) {
	args := m.Called(ctx, job, variables)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedEngine) WorkflowStatusShouldBe(ctx context.Context, status provider.Status) error {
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

func (m *MockBasedEngine) WorkflowShouldHaveTheArtifacts(ctx context.Context, artifacts []string) error {
	return m.Called(ctx, artifacts).Error(0)
}

func (m *MockBasedEngine) JobsShouldBe(ctx context.Context, jobs []provider.JobRow) error {
	return m.Called(ctx, jobs).Error(0)
}

func (m *MockBasedEngine) JobsShouldBeExactly(ctx context.Context, jobs []provider.JobRow) error {
	return m.Called(ctx, jobs).Error(0)
}

func (m *MockBasedEngine) JobShouldExist(ctx context.Context, job string) error {
	return m.Called(ctx, job).Error(0)
}

func (m *MockBasedEngine) NoJobShouldExist(ctx context.Context, job string) error {
	return m.Called(ctx, job).Error(0)
}

func (m *MockBasedEngine) JobStatusShouldBe(ctx context.Context, job string, status provider.Status) error {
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

func (m *MockBasedEngine) JobLogShouldNotContain(ctx context.Context, job string, text string) error {
	return m.Called(ctx, job, text).Error(0)
}

func (m *MockBasedEngine) JobLogShouldMatch(ctx context.Context, job string, re *regexp.Regexp) error {
	return m.Called(ctx, job, re).Error(0)
}

func (m *MockBasedEngine) JobLogShouldNotMatch(ctx context.Context, job string, re *regexp.Regexp) error {
	return m.Called(ctx, job, re).Error(0)
}

func (m *MockBasedEngine) JobShouldHaveAnArtifact(ctx context.Context, job string, artifact string) error {
	return m.Called(ctx, job, artifact).Error(0)
}

func (m *MockBasedEngine) JobShouldHaveTheArtifacts(ctx context.Context, job string, artifacts []string) error {
	return m.Called(ctx, job, artifacts).Error(0)
}

// nextContext is the ctx a mocked action returns: the one set with Return, else the
// one it was given.
func nextContext(args mock.Arguments, ctx context.Context) context.Context {
	if next, ok := args.Get(0).(context.Context); ok {
		return next
	}
	return ctx
}
