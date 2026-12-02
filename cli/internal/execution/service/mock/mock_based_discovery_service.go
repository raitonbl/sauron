package mock

import (
	"context"
	"os"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

type MockBasedDiscoveryService struct {
	mock.Mock
}

func (m *MockBasedDiscoveryService) Discover(ctx context.Context, root *os.Root, path string) ([]model.FeatureSource, error) {
	args := m.Called(ctx, root, path)
	sources, _ := args.Get(0).([]model.FeatureSource)
	return sources, args.Error(1)
}
