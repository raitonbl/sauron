package mock

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type MockBasedPackages struct {
	mock.Mock
}

func (m *MockBasedPackages) PackageShouldExist(ctx context.Context, eco service.PackageEcosystem, coordinate string) error {
	return m.Called(ctx, eco, coordinate).Error(0)
}

func (m *MockBasedPackages) PackageShouldNotExist(ctx context.Context, eco service.PackageEcosystem, coordinate string) error {
	return m.Called(ctx, eco, coordinate).Error(0)
}

func (m *MockBasedPackages) PackageIsDownloaded(ctx context.Context, eco service.PackageEcosystem, coordinate, alias string) (context.Context, error) {
	args := m.Called(ctx, eco, coordinate, alias)
	return nextContext(args, ctx), args.Error(1)
}
