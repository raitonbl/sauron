package builtin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

type MockBasedResolver struct {
	mock.Mock
}

func (m *MockBasedResolver) Resolve(ctx context.Context, coordinate string) (service.ResolvedPackage, error) {
	args := m.Called(ctx, coordinate)
	r, _ := args.Get(0).(service.ResolvedPackage)
	return r, args.Error(1)
}
