package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/service"
)

type MockBasedRunner struct {
	mock.Mock
}

func (m *MockBasedRunner) Run(ctx context.Context, plan service.RunPlan) error {
	return m.Called(ctx, plan).Error(0)
}
