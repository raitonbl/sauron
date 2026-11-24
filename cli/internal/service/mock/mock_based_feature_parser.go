package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/service"
)

type MockBasedFeatureParser struct {
	mock.Mock
}

func (m *MockBasedFeatureParser) Parse(ctx context.Context, src service.Source) (service.Feature, error) {
	args := m.Called(ctx, src)
	feature, _ := args.Get(0).(service.Feature)
	return feature, args.Error(1)
}
