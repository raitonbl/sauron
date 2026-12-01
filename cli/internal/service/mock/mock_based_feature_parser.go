package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type MockBasedFeatureParser struct {
	mock.Mock
}

func (m *MockBasedFeatureParser) Parse(ctx context.Context, src service.FeatureSource) (service.FeatureFile, error) {
	args := m.Called(ctx, src)
	feature, _ := args.Get(0).(service.FeatureFile)
	return feature, args.Error(1)
}
