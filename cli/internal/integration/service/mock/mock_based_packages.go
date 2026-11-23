package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedPackages is the testify mock of service.Packages.
type MockBasedPackages struct {
	mock.Mock
}

func (m *MockBasedPackages) PackageShouldExist(ctx context.Context, eco service.Ecosystem, coordinate string) error {
	return m.Called(ctx, eco, coordinate).Error(0)
}

func (m *MockBasedPackages) PackageShouldNotExist(ctx context.Context, eco service.Ecosystem, coordinate string) error {
	return m.Called(ctx, eco, coordinate).Error(0)
}

func (m *MockBasedPackages) PackageIsDownloaded(ctx context.Context, eco service.Ecosystem, coordinate, alias string) (context.Context, error) {
	args := m.Called(ctx, eco, coordinate, alias)
	return nextContext(args, ctx), args.Error(1)
}
