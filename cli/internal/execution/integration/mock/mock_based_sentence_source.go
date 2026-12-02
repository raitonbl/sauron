package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
)

type MockBasedSentenceSource struct {
	mock.Mock
}

func (m *MockBasedSentenceSource) Definitions(ctx context.Context, types runtime.ParameterTypes) ([]integration.SentenceDefinition, error) {
	args := m.Called(ctx, types)
	definitions, _ := args.Get(0).([]integration.SentenceDefinition)
	return definitions, args.Error(1)
}
