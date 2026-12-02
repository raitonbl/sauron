package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

type MockBasedFeatureParser struct {
	mock.Mock
}

func (m *MockBasedFeatureParser) Parse(ctx context.Context, src model.FeatureSource) (model.FeatureFile, error) {
	args := m.Called(ctx, src)
	feature, _ := args.Get(0).(model.FeatureFile)
	return feature, args.Error(1)
}
