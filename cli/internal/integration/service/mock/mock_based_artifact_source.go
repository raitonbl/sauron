package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedArtifactSource is the testify mock of service.ArtifactSource.
type MockBasedArtifactSource struct {
	mock.Mock
}

func (m *MockBasedArtifactSource) WorkflowArtifact(ctx context.Context, name string) (service.Artifact, error) {
	args := m.Called(ctx, name)
	a, _ := args.Get(0).(service.Artifact)
	return a, args.Error(1)
}

func (m *MockBasedArtifactSource) JobArtifact(ctx context.Context, job, path string) ([]service.Artifact, error) {
	args := m.Called(ctx, job, path)
	a, _ := args.Get(0).([]service.Artifact)
	return a, args.Error(1)
}

func (m *MockBasedArtifactSource) JobArtifacts(ctx context.Context, job string) ([]service.Artifact, error) {
	args := m.Called(ctx, job)
	a, _ := args.Get(0).([]service.Artifact)
	return a, args.Error(1)
}
