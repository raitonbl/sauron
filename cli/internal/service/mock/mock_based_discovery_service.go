package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// MockBasedDiscoveryService is the testify mock of service.DiscoveryService.
type MockBasedDiscoveryService struct {
	mock.Mock
}

// Discover returns what the expectation set with On("Discover", ctx, path).Return(sources, err).
func (m *MockBasedDiscoveryService) Discover(ctx context.Context, path string) ([]service.Source, error) {
	args := m.Called(ctx, path)
	sources, _ := args.Get(0).([]service.Source)
	return sources, args.Error(1)
}
