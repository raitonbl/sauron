package plugin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/hecate/plugin-sdk/extension"
)

// MockBasedExtensionFactory is the testify mock of ExtensionFactory.
type MockBasedExtensionFactory struct {
	mock.Mock
}

func (m *MockBasedExtensionFactory) New(ctx context.Context, cfg extension.Configuration) (Extension, error) {
	args := m.Called(ctx, cfg)
	ext, _ := args.Get(0).(Extension)
	return ext, args.Error(1)
}
