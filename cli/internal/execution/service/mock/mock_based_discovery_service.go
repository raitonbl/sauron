package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type MockBasedDiscoveryService struct {
	mock.Mock
}

func (m *MockBasedDiscoveryService) Discover(ctx context.Context, src *service.ProjectSource) ([]model.FeatureSource, error) {
	args := m.Called(ctx, src)
	sources, _ := args.Get(0).([]model.FeatureSource)
	return sources, args.Error(1)
}
