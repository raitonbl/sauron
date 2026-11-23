package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedArtifacts is the testify mock of service.Artifacts.
type MockBasedArtifacts struct {
	mock.Mock
}

func (m *MockBasedArtifacts) WorkflowArtifactIsDownloaded(ctx context.Context, name, alias string) (context.Context, error) {
	args := m.Called(ctx, name, alias)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedArtifacts) WorkflowArtifactIsDownloadedAgain(ctx context.Context, name, alias string) (context.Context, error) {
	args := m.Called(ctx, name, alias)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedArtifacts) WorkflowArtifactShouldContain(ctx context.Context, name string, entries []service.Entry) error {
	return m.Called(ctx, name, entries).Error(0)
}

func (m *MockBasedArtifacts) WorkflowArtifactShouldContainExactly(ctx context.Context, name string, entries []service.Entry) error {
	return m.Called(ctx, name, entries).Error(0)
}

func (m *MockBasedArtifacts) WorkflowArtifactShouldNotContain(ctx context.Context, name string, entries []service.Entry) error {
	return m.Called(ctx, name, entries).Error(0)
}

func (m *MockBasedArtifacts) WorkflowArtifactShouldHaveChecksum(ctx context.Context, name string, alg service.Algorithm, digest string) error {
	return m.Called(ctx, name, alg, digest).Error(0)
}

func (m *MockBasedArtifacts) WorkflowArtifactShouldMatchChecksumFile(ctx context.Context, name string, sums service.FileRef) error {
	return m.Called(ctx, name, sums).Error(0)
}

func (m *MockBasedArtifacts) JobArtifactIsDownloaded(ctx context.Context, job, path, alias string) (context.Context, error) {
	args := m.Called(ctx, job, path, alias)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedArtifacts) JobArtifactIsDownloadedAgain(ctx context.Context, job, path, alias string) (context.Context, error) {
	args := m.Called(ctx, job, path, alias)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedArtifacts) JobArtifactsAreDownloaded(ctx context.Context, job, alias string) (context.Context, error) {
	args := m.Called(ctx, job, alias)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedArtifacts) JobArtifactsAreDownloadedAgain(ctx context.Context, job, alias string) (context.Context, error) {
	args := m.Called(ctx, job, alias)
	return nextContext(args, ctx), args.Error(1)
}

func (m *MockBasedArtifacts) JobArtifactShouldContain(ctx context.Context, job, path string, entries []service.Entry) error {
	return m.Called(ctx, job, path, entries).Error(0)
}

func (m *MockBasedArtifacts) JobArtifactShouldContainExactly(ctx context.Context, job, path string, entries []service.Entry) error {
	return m.Called(ctx, job, path, entries).Error(0)
}

func (m *MockBasedArtifacts) JobArtifactShouldNotContain(ctx context.Context, job, path string, entries []service.Entry) error {
	return m.Called(ctx, job, path, entries).Error(0)
}

func (m *MockBasedArtifacts) JobArtifactsShouldContain(ctx context.Context, job string, entries []service.Entry) error {
	return m.Called(ctx, job, entries).Error(0)
}

func (m *MockBasedArtifacts) JobArtifactsShouldContainExactly(ctx context.Context, job string, entries []service.Entry) error {
	return m.Called(ctx, job, entries).Error(0)
}

func (m *MockBasedArtifacts) JobArtifactsShouldNotContain(ctx context.Context, job string, entries []service.Entry) error {
	return m.Called(ctx, job, entries).Error(0)
}

func (m *MockBasedArtifacts) JobArtifactShouldHaveChecksum(ctx context.Context, job, path string, alg service.Algorithm, digest string) error {
	return m.Called(ctx, job, path, alg, digest).Error(0)
}

func (m *MockBasedArtifacts) JobArtifactShouldMatchChecksumFile(ctx context.Context, job, path string, sums service.FileRef) error {
	return m.Called(ctx, job, path, sums).Error(0)
}

func (m *MockBasedArtifacts) JobArtifactShouldMatchChecksumArtifact(ctx context.Context, job, path, sums string) error {
	return m.Called(ctx, job, path, sums).Error(0)
}
