package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

type MockBasedProjectResolver struct {
	mock.Mock
}

func (m *MockBasedProjectResolver) Open(ctx context.Context, name, commit string) (*service.ProjectSource, error) {
	args := m.Called(ctx, name, commit)
	src, _ := args.Get(0).(*service.ProjectSource)
	return src, args.Error(1)
}

func (m *MockBasedProjectResolver) Checkout(ctx context.Context, name, commit, dir string) (*service.ProjectSource, error) {
	args := m.Called(ctx, name, commit, dir)
	src, _ := args.Get(0).(*service.ProjectSource)
	return src, args.Error(1)
}

func (m *MockBasedProjectResolver) SaveValues(ctx context.Context, name string, changes []service.ValueChange) error {
	return m.Called(ctx, name, changes).Error(0)
}
