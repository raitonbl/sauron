package integration

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
)

// The package cannot import integration/mock, which imports it.
type MockBasedSentenceSource struct {
	mock.Mock
}

func (m *MockBasedSentenceSource) Definitions(ctx context.Context, types runtime.ParameterTypes) ([]SentenceDefinition, error) {
	args := m.Called(ctx, types)
	definitions, _ := args.Get(0).([]SentenceDefinition)
	return definitions, args.Error(1)
}
