package mock

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// MockBasedContainers is the testify mock of service.Containers.
type MockBasedContainers struct {
	mock.Mock
}

func (m *MockBasedContainers) ContainerIsRun(ctx context.Context, alias, image string, args []string) (context.Context, error) {
	called := m.Called(ctx, alias, image, args)
	return nextContext(called, ctx), called.Error(1)
}

func (m *MockBasedContainers) ContainerIsStarted(ctx context.Context, alias, image string) (context.Context, error) {
	called := m.Called(ctx, alias, image)
	return nextContext(called, ctx), called.Error(1)
}

func (m *MockBasedContainers) ContainerRuns(ctx context.Context, alias string, args []string) (context.Context, error) {
	called := m.Called(ctx, alias, args)
	return nextContext(called, ctx), called.Error(1)
}
