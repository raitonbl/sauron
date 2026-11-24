package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/service"
)

type MockBasedDiscoveryService struct {
	mock.Mock
}

func (m *MockBasedDiscoveryService) Discover(ctx context.Context, path string) ([]service.Source, error) {
	args := m.Called(ctx, path)
	sources, _ := args.Get(0).([]service.Source)
	return sources, args.Error(1)
}
