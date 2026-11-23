package builtin

import (
	"context"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/lifecycle"
	servicemock "github.com/delfimarime/sauron/cli/internal/integration/service/mock"
)

// MockBasedCleanableEngine is the testify mock of cleanableEngine.
type MockBasedCleanableEngine struct {
	servicemock.MockBasedEngine
}

func (m *MockBasedCleanableEngine) Cleanup(ctx context.Context, opts lifecycle.UndoOptions) error {
	return m.Called(ctx, opts).Error(0)
}

func (m *MockBasedCleanableEngine) WorkflowArtifact(ctx context.Context, name string) (service.Artifact, error) {
	args := m.Called(ctx, name)
	a, _ := args.Get(0).(service.Artifact)
	return a, args.Error(1)
}

func (m *MockBasedCleanableEngine) JobArtifact(ctx context.Context, job, path string) ([]service.Artifact, error) {
	args := m.Called(ctx, job, path)
	a, _ := args.Get(0).([]service.Artifact)
	return a, args.Error(1)
}

func (m *MockBasedCleanableEngine) JobArtifacts(ctx context.Context, job string) ([]service.Artifact, error) {
	args := m.Called(ctx, job)
	a, _ := args.Get(0).([]service.Artifact)
	return a, args.Error(1)
}
