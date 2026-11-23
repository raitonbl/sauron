package builtin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// MockBasedResolver is the testify mock of resolver.
type MockBasedResolver struct {
	mock.Mock
}

func (m *MockBasedResolver) Resolve(ctx context.Context, coordinate string) (service.Resolved, error) {
	args := m.Called(ctx, coordinate)
	r, _ := args.Get(0).(service.Resolved)
	return r, args.Error(1)
}
