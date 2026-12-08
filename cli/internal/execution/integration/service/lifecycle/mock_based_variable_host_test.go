package lifecycle

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type MockBasedVariableHost struct {
	mock.Mock
}

func (m *MockBasedVariableHost) RequireProject() error {
	return m.Called().Error(0)
}

func (m *MockBasedVariableHost) Variables(ctx context.Context) (map[string]ExistingVariable, error) {
	args := m.Called(ctx)
	v, _ := args.Get(0).(map[string]ExistingVariable)
	return v, args.Error(1)
}

func (m *MockBasedVariableHost) CreateVariable(ctx context.Context, v service.Variable) error {
	return m.Called(ctx, v).Error(0)
}

func (m *MockBasedVariableHost) UpdateVariable(ctx context.Context, v service.Variable, was ExistingVariable) error {
	return m.Called(ctx, v, was).Error(0)
}
